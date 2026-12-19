#!/usr/bin/env bash
# Venta flash: k6 con 500 VUs x 2 min contra un evento NUEVO de 1,000 asientos, a través de la fachada Envoy.
# Registra: salida de k6, evolución de réplicas/HPA, lag de Kafka y verificación de cero sobreventa.
# Opcional: DRENAR_EN=40 -> a los 40 s drena un worker (sin BD) en pleno ataque y lo restaura al final (prueba de nodo del enunciado).
# Uso: ./venta-flash.sh            (VUS=500 DURATION=2m por defecto)   |   VUS=50 DURATION=30s ./venta-flash.sh  (ensayo corto)
set -euo pipefail; HERE="$(cd "$(dirname "$0")" && pwd)"; source "$HERE/lib.sh"
VUS="${VUS:-500}"; DURATION="${DURATION:-2m}"; TS=$(date +%Y%m%d-%H%M%S); OUT="$EVID/venta-flash-$TS"; mkdir -p "$OUT"
"$HERE/reset-evento.sh"; EV=$(evento_id)
pf plataforma keycloak 18080 8080
log "Estado inicial"; kubectl -n $NS_APP get hpa,pods -o wide | tee "$OUT/00-antes.txt"
( while true; do date +%T >> "$OUT/hpa-timeline.txt"; kubectl -n $NS_APP get hpa --no-headers >> "$OUT/hpa-timeline.txt"; sleep 10; done ) & WATCH=$!
trap 'kill $WATCH 2>/dev/null || true; cleanup_pf' EXIT
if [ -n "${DRENAR_EN:-}" ]; then ( sleep "$DRENAR_EN"; "$HERE/falla.sh" drenar-nodo inyectar > "$OUT/drain.txt" 2>&1 ) & DRAIN=$!; fi
log "Lanzando k6: $VUS VUs, $DURATION, evento $EV"
cd "$FASE2/tests/k6"
set +e
GRPC_ADDR=127.0.0.1:30080 VUS=$VUS DURATION=$DURATION EVENTO_ID=$EV \
  KEYCLOAK_TOKEN_URL=http://localhost:18080/realms/ticketera/protocol/openid-connect/token \
  KC_USER=comprador1 KC_PASS=1234 KC_CLIENT_ID=ticketera-client k6 run --summary-export "$OUT/k6-summary.json" venta_flash.js 2>&1 | tee "$OUT/k6.txt"
K6RC=${PIPESTATUS[0]}; set -e
kill $WATCH 2>/dev/null || true
[ -n "${DRAIN:-}" ] && { wait $DRAIN 2>/dev/null; log "Drenaje ejecutado durante la venta:"; tail -n 8 "$OUT/drain.txt"; "$HERE/falla.sh" drenar-nodo restaurar; }
log "Estado final (¿escaló el HPA?)"; kubectl -n $NS_APP get hpa,pods -o wide | tee "$OUT/99-despues.txt"
MAXREP=$(grep -E "^[a-z]+ +Deployment" "$OUT/hpa-timeline.txt" | awk '{print $6}' | sort -n | tail -n 1)
log "Máximo de réplicas observado en algún HPA: ${MAXREP:-?}"
log "Esperando ${ESPERA_SAGA:-45}s a que la Saga (pagos -> confirmación) termine de procesar"; sleep "${ESPERA_SAGA:-45}"
"$HERE/verificar-cero-sobreventa.sh" "$EV" 2>&1 | tee "$OUT/verificacion-cero-sobreventa.txt"
log "k6 terminó con código $K6RC (0 = umbrales p95/errores cumplidos). Evidencia en $OUT"
echo "Para Grafana: capturar ahora los dashboards (rango: últimos 15 min)."
