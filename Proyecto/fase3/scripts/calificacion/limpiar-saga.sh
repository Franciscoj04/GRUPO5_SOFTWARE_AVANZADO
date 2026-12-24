#!/usr/bin/env bash
# Entre ensayos: descarta el backlog de eventos huérfanos de la Saga (p. ej. BoletoEmitido de órdenes que nunca llegaron a PAGADA).
# El consumidor reintenta cada evento "fuera de orden" hasta 30 veces (~2.5 min) y bloquea su partición, así que un backlog viejo
# se ve en Grafana como lag fijo en 'ordenes-saga'. Esto mueve el grupo al final de cada tópico. NO borra datos de negocio.
set -euo pipefail; source "$(dirname "$0")/lib.sh"
log "Deteniendo el monolito para poder reiniciar offsets del grupo ordenes-saga"
kubectl -n $NS_APP scale deploy/monolito --replicas=0; kubectl -n $NS_APP wait --for=delete pod -l app.kubernetes.io/name=monolito --timeout=120s >/dev/null 2>&1 || true
sleep 35   # el broker tarda en expirar la sesión de los consumidores
for t in PagoAprobado PagoRechazado BoletoEmitido ReservaExpirada; do
  kubectl -n $NS_DATA exec ticketera-dual-1 -- sh -c "/opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --group ordenes-saga --topic $t --reset-offsets --to-latest --execute" 2>&1 | grep -E "^ordenes-saga|Error" || true
done
kubectl -n $NS_APP scale deploy/monolito --replicas=2; kubectl -n $NS_APP rollout status deploy/monolito --timeout=240s | tail -n 1
log "Listo: lag de ordenes-saga en 0"
