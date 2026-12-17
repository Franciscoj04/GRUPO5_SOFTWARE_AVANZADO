#!/usr/bin/env bash
# Prueba de duplicados: publica el MISMO evento 100 veces, reinicia el consumidor a mitad del envío
# y comprueba que solo existe UN cobro (Redis) y UN PagoProcesado (pagos.procesados).
set -Eeuo pipefail
export MSYS_NO_PATHCONV=1   # Git Bash (Windows) no debe reescribir rutas como /opt/kafka/...

NAMESPACE="${NAMESPACE:-ticketera}"
TOTAL="${TOTAL:-100}"
RESTART_AFTER="${RESTART_AFTER:-20}"        # reiniciar cuando se hayan enviado N eventos
BROKER_POD="${BROKER_POD:-ticketera-kafka-dual-role-0}"
KAFKA_BIN="${KAFKA_BIN:-/opt/kafka/bin}"
ORDER_ID="${ORDER_ID:-orden-dup-$(date +%s)}"
IDEM_KEY="idem-$ORDER_ID"
SENT_FILE="$(mktemp)"
SENDER_PID=""

cleanup() {
  [[ -n "$SENDER_PID" ]] && kill "$SENDER_PID" >/dev/null 2>&1 || true
  rm -f "$SENT_FILE"
}
trap cleanup EXIT

k() { kubectl -n "$NAMESPACE" "$@"; }
redis() { k exec deploy/redis -- redis-cli "$@" | tr -d '\r'; }

# Suma de los offsets finales de pagos.procesados (= número de PagoProcesado publicados históricamente).
pagos_total() {
  k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-get-offsets.sh" \
    --bootstrap-server localhost:9092 --topic pagos.procesados --time -1 \
    | awk -F: '{s+=$3} END {print s+0}'
}

echo "== Prueba de duplicados: $TOTAL envíos de orden=$ORDER_ID idem=$IDEM_KEY =="
k wait --for=condition=Available deployment/productor deployment/consumidor deployment/redis --timeout=180s

PAGOS_ANTES="$(pagos_total)"
echo "PagoProcesado en pagos.procesados antes: $PAGOS_ANTES"

echo "1) Enviando $TOTAL veces el mismo evento (mismo ordenId e idempotencyKey) vía gRPC CrearOrden..."
k exec deploy/productor -- sh -c "
  i=1
  while [ \$i -le $TOTAL ]; do
    /usr/local/bin/productor publish --addr=127.0.0.1:8080 \
      --orden-id='$ORDER_ID' --asiento=D-1 --monto=250.00 --moneda=GTQ \
      --idempotency-key='$IDEM_KEY' >/dev/null && echo \$i
    i=\$((i+1))
  done" > "$SENT_FILE" &
SENDER_PID=$!

echo "2) Esperando $RESTART_AFTER envíos para reiniciar el consumidor a mitad del procesamiento..."
until [[ "$(wc -l < "$SENT_FILE")" -ge "$RESTART_AFTER" ]] || ! kill -0 "$SENDER_PID" 2>/dev/null; do sleep 0.2; done
echo "   enviados hasta ahora: $(wc -l < "$SENT_FILE") -> kubectl rollout restart deployment/consumidor"
k rollout restart deployment/consumidor
k rollout status deployment/consumidor --timeout=180s

wait "$SENDER_PID" || true
SENDER_PID=""
ENVIADOS="$(wc -l < "$SENT_FILE")"
echo "3) Envíos completados: $ENVIADOS"

echo "4) Esperando a que el consumidor procese todo (idem:$IDEM_KEY = COMPLETADO)..."
for _ in $(seq 1 120); do
  [[ "$(redis GET "idem:$IDEM_KEY")" == "COMPLETADO" ]] && break
  sleep 1
done
sleep 10   # margen para que el grupo drene los duplicados restantes

ESTADO="$(redis GET "idem:$IDEM_KEY")"
COBROS="$(redis GET "cobros:count:$IDEM_KEY")"
TTL="$(redis TTL "idem:$IDEM_KEY")"
PAGOS_DESPUES="$(pagos_total)"
PAGOS=$((PAGOS_DESPUES - PAGOS_ANTES))

echo
echo "== Resultado =="
echo "Eventos enviados ........................ $ENVIADOS"
echo "Redis idem:$IDEM_KEY ..... $ESTADO (TTL ${TTL}s)"
echo "Redis cobros:count:$IDEM_KEY ... ${COBROS:-0}"
echo "PagoProcesado nuevos en pagos.procesados  $PAGOS"
echo "-- Logs del consumidor (resumen) --"
k logs deploy/consumidor --tail=400 | grep -E "\[COBRO\]|\[IDEMPOTENCIA\]" | sed -E 's/^.{0,24}//' | sort | uniq -c | sort -rn | head -8 || true

if [[ "$ESTADO" == "COMPLETADO" && "${COBROS:-0}" == "1" && "$PAGOS" == "1" ]]; then
  echo "PASS: $ENVIADOS eventos duplicados -> un solo cobro registrado."
else
  echo "FAIL: se esperaba estado=COMPLETADO, cobros=1 y pagos=1." >&2
  exit 1
fi
