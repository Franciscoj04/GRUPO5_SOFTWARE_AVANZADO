#!/usr/bin/env bash
# Pagos se cae: la orden espera en Kafka y termina sola al volver.   ./pagos.sh romper | diagnosticar | corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
orden() { psql_mon -F ' | ' -c "select id, estado from orders.ordenes order by creada_en desc limit 1" 2>/dev/null; }
case "${1:-}" in
romper) titulo "Pagos con 0 réplicas"; ver kubectl -n $APP scale deploy/payments --replicas=0
  kubectl -n $APP wait --for=delete pod -l app.kubernetes.io/name=payments --timeout=60s >/dev/null 2>&1
  titulo "Compra con Pagos caído (en segundo plano)"; nohup "$PY" "$FASE3/scripts/gcp/compra.py" >"$ESTADO/compra-pagos.log" 2>&1 & sleep 8; echo "orden: $(orden)"
  nota "ServicioCaido llega a Discord en 1 a 2 minutos." ;;
diagnosticar)
  titulo "1. Servicio"; ver kubectl -n $APP get deploy payments
  titulo "2. Mensajes esperando en Kafka"; prom 'sum by (consumergroup) (kafka_consumergroup_lag{consumergroup=~"pagos.*"})'
  titulo "3. Última orden (no se perdió)"; orden
  titulo "4. Alertas"; prom alertas | grep Discord || echo "aún ninguna" ;;
corregir) titulo "Pagos de vuelta"; ver kubectl -n $APP scale deploy/payments --replicas=2; ver kubectl -n $APP rollout status deploy/payments --timeout=180s
  for _ in $(seq 10); do sleep 4; orden | grep -q PENDIENTE || break; done; echo "orden: $(orden)"
  nota "Explicar: Kafka guardó el evento; Pagos es idempotente (Redis + tabla), así que no cobra dos veces." ;;
*) sed -n 2p "$0" ;;
esac
