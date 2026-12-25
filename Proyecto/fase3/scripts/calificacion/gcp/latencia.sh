#!/usr/bin/env bash
# CASO 4: inyectan latencia.   ./latencia.sh romper [300]  |  diagnosticar  |  corregir      (milisegundos)
# Genera tráfico durante la falla: sin tráfico, ni el detector ni los SLOs tienen qué medir.
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
pods() { kubectl -n $APP get pods -l app.kubernetes.io/name=inventory --field-selector=status.phase=Running -o jsonpath='{.items[*].metadata.name}'; }
case "${1:-}" in
romper)
  MS="${2:-300}"
  nota "Tráfico normal de fondo por 10 minutos"; nohup "$PY" "$FASE3/scripts/gcp/compra.py" --segundos 600 --por-segundo 2 --compra-cada 5 >"$ESTADO/trafico.log" 2>&1 & disown
  sleep 45
  titulo "Agregando $MS ms a la red de cada pod de Inventario ($(date +%T))"
  for p in $(pods); do
    kubectl -n $APP debug "$p" --image=nicolaka/netshoot --profile=netadmin -q -c "caos-$(date +%s)" -- \
      sh -c "tc qdisc replace dev eth0 root netem delay ${MS}ms && tc qdisc show dev eth0 && sleep 1800" >/dev/null
    ok "$p"
  done
  nota "En 1 a 3 minutos: AnomaliaLatencia y LatenciaReservaAlta en Discord." ;;
diagnosticar)
  titulo "1. Métrica: p95 de ReservarAsiento (objetivo 0.5 s)"; prom 'ticketera:reservar_asiento:p95_segundos'
  titulo "2. Detector (Random Cut Forest)"; kubectl -n $APP logs deploy/detector --tail=400 | grep 'anomalia detectada' | tail -3 || true
  prom 'ticketera_anomaly_latency_ms'; prom 'increase(ticketera_anomalies_total[5m])'
  titulo "3. Logs: las solicitudes más lentas de Inventario"
  kubectl -n $APP logs -l app.kubernetes.io/name=inventory --tail=300 | "$PY" -c '
import json,sys
f=[json.loads(l) for l in sys.stdin if "duration_ms" in l]
for m in sorted(f,key=lambda m:-m["duration_ms"])[:4]: print(m["duration_ms"],"ms",m["method"].split("/")[-1],"trace_id="+m["trace_id"])'
  nota "4. Traza: pegar el trace_id en Grafana → Explore → Jaeger. El tiempo está dentro de inventory, no en el monolito."
  titulo "5. Causa: ¿hay retraso en la red del pod?"
  for p in $(pods); do C=$(kubectl -n $APP get pod "$p" -o jsonpath='{.spec.ephemeralContainers[-1:].name}'); [ -n "$C" ] && { echo "$p: contenedor efímero $C"; kubectl -n $APP exec "$p" -c "$C" -- tc qdisc show dev eth0 2>/dev/null; }; done
  kubectl get networkchaos -A 2>/dev/null
  titulo "6. Alertas"; prom alertas | grep Discord || echo "ninguna" ;;
corregir)
  titulo "Reemplazando los pods (el retraso vive en la red de cada pod)"
  ver kubectl -n $APP rollout restart deploy/inventory; ver kubectl -n $APP rollout status deploy/inventory --timeout=180s
  kubectl delete networkchaos -A --all 2>/dev/null; ok "Corregido $(date +%T). El p95 baja en 2 minutos." ;;
*) sed -n 2p "$0" ;;
esac
