#!/usr/bin/env bash
# Evidencia de persistencia (enunciado §4): los StatefulSets con PVC conservan los datos al matar sus pods.
# Escribe marcas, elimina cada pod con estado, espera a que vuelva y comprueba que los datos siguen.
set -uo pipefail; HERE="$(cd "$(dirname "$0")" && pwd)"; source "$HERE/lib.sh"
OUT="$EVID/persistencia-$(date +%Y%m%d-%H%M%S).txt"; FAIL=0
chk() { if [ "$2" = "$3" ]; then echo "  OK   $1: antes=$2 después=$3"; else echo "  FALLA $1: antes=$2 después=$3"; FAIL=1; fi; }
{
log "PostgreSQL (inventory, monolito, payments): contar filas, matar pod, recontar"
for db in inventory:inventory:inventory_db:"select count(*) from inventory.asientos" \
          monolito:ticketera:ticketera_db:"select count(*) from orders.ordenes" \
          payments:payments:payments_db:"select count(*) from payments.pagos"; do
  IFS=: read svc user dbn q <<<"$db"; POD=postgres-$svc-0
  psql_$([ $svc = inventory ] && echo inv || ([ $svc = monolito ] && echo mon || echo pay)) -Atc "create table if not exists public.marca_persistencia(v text); insert into public.marca_persistencia values ('$(date +%s)')" >/dev/null
  B=$(kubectl -n $NS_DATA exec $POD -- psql -U $user -d $dbn -Atc "$q"); M=$(kubectl -n $NS_DATA exec $POD -- psql -U $user -d $dbn -Atc "select count(*) from public.marca_persistencia")
  kubectl -n $NS_DATA delete pod $POD --grace-period=0 --force >/dev/null 2>&1; kubectl -n $NS_DATA wait --for=condition=Ready pod/$POD --timeout=180s >/dev/null
  A=$(kubectl -n $NS_DATA exec $POD -- psql -U $user -d $dbn -Atc "$q"); MA=$(kubectl -n $NS_DATA exec $POD -- psql -U $user -d $dbn -Atc "select count(*) from public.marca_persistencia")
  chk "$POD filas ($q)" "$B" "$A"; chk "$POD marca escrita antes del kill" "$M" "$MA"
  kubectl -n $NS_DATA exec $POD -- psql -U $user -d $dbn -Atc "drop table public.marca_persistencia" >/dev/null
done
log "Redis (AOF + PVC)"
kubectl -n $NS_DATA exec redis-0 -- redis-cli set marca:persistencia "ok-$(date +%s)" >/dev/null; B=$(kubectl -n $NS_DATA exec redis-0 -- redis-cli get marca:persistencia)
kubectl -n $NS_DATA delete pod redis-0 --grace-period=0 --force >/dev/null 2>&1; kubectl -n $NS_DATA wait --for=condition=Ready pod/redis-0 --timeout=120s >/dev/null
A=$(kubectl -n $NS_DATA exec redis-0 -- redis-cli get marca:persistencia); chk "redis clave marca:persistencia" "$B" "$A"; kubectl -n $NS_DATA exec redis-0 -- redis-cli del marca:persistencia >/dev/null
log "Kafka (3 brokers con PVC): mensajes del tópico PagoAprobado antes/después de matar un broker"
cnt() { kubectl -n $NS_DATA exec ticketera-dual-1 -- sh -c '/opt/kafka/bin/kafka-get-offsets.sh --bootstrap-server localhost:9092 --topic PagoAprobado' 2>/dev/null | awk -F: '{s+=$3} END{print s+0}'; }
B=$(cnt); [ "${B:-0}" -gt 0 ] || { warn "  FALLA: el tópico PagoAprobado no tiene mensajes (¿se corrió una venta antes?)"; FAIL=1; }
 kubectl -n $NS_DATA delete pod ticketera-dual-0 --grace-period=0 --force >/dev/null 2>&1; sleep 10
kubectl -n $NS_DATA wait kafka/ticketera --for=condition=Ready --timeout=300s >/dev/null; A=$(cnt); chk "PagoAprobado offsets totales" "$B" "$A"
log "PVC"; kubectl -n $NS_DATA get pvc
[ $FAIL = 0 ] && log "RESULTADO: persistencia OK" || warn "RESULTADO: HAY FALLAS"
} 2>&1 | tee "$OUT"; echo "Evidencia: $OUT"
