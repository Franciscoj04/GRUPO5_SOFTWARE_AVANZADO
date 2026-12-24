#!/usr/bin/env bash
# Inyecta / restaura las fallas que el auxiliar puede pedir en la calificación (enunciado §7).
# Uso:  ./falla.sh listar
#       ./falla.sh <caso> inyectar [arg]      ./falla.sh <caso> restaurar
# Casos: borrar-pods-pagos | drenar-nodo | romper-secret | romper-probe | detener-broker | helm-defectuoso | latencia
set -uo pipefail; source "$(dirname "$0")/lib.sh"
CASO="${1:-listar}"; ACC="${2:-inyectar}"; ARG="${3:-}"
case "$CASO" in
listar) sed -n '2,7p' "$0"; exit 0 ;;

borrar-pods-pagos)
  if [ "$ACC" = inyectar ]; then
    log "Borrando TODOS los pods de Pagos (kill inmediato)"
    kubectl -n $NS_APP delete pod -l app.kubernetes.io/name=payments --grace-period=0 --force
    echo "Esperado: Kafka acumula lag en grupo pagos-operacion; ReplicaSet recrea los pods; al volver, drena el lag sin pagos duplicados (idempotencia Redis + outbox)."
  else kubectl -n $NS_APP rollout status deploy/payments --timeout=240s; fi ;;

drenar-nodo)
  if [ "$ACC" = inyectar ]; then
    NODE="${ARG:-$(kubectl get nodes --no-headers -l '!node-role.kubernetes.io/control-plane,rol!=datos' | awk 'NR==1{print $1}')}"
    echo "$NODE" > "$STATE/nodo_drenado"; log "Drenando $NODE (sin estado local; los PDB respetan minAvailable=1). NO drenar el nodo rol=datos: aloja las BD (instancia única)"
    kubectl drain "$NODE" --ignore-daemonsets --delete-emptydir-data --force --timeout=300s
    kubectl get pods -A -o wide --no-headers | grep -E "aplicacion|datos" | awk '{print $1,$2,$4,$8}' | column -t
  else
    NODE="${ARG:-$(cat "$STATE/nodo_drenado" 2>/dev/null)}"; log "uncordon $NODE"; kubectl uncordon "$NODE"
  fi ;;

romper-secret)
  if [ "$ACC" = inyectar ]; then
    kubectl -n $NS_APP get secret payments-secrets -o jsonpath='{.data.DB_PASSWORD}' > "$STATE/payments_db_password.b64"
    log "Cambiando DB_PASSWORD de payments-secrets por un valor incorrecto y reiniciando"
    kubectl -n $NS_APP patch secret payments-secrets -p "{\"data\":{\"DB_PASSWORD\":\"$(printf 'incorrecta' | base64)\"}}"
    kubectl -n $NS_APP rollout restart deploy/payments
    echo "Esperado: pods nuevos en CrashLoopBackOff/no Ready (password authentication failed); los viejos siguen sirviendo por maxUnavailable=0."
  else
    log "Restaurando el Secret"; kubectl -n $NS_APP patch secret payments-secrets -p "{\"data\":{\"DB_PASSWORD\":\"$(cat "$STATE/payments_db_password.b64")\"}}"
    kubectl -n $NS_APP rollout restart deploy/payments; kubectl -n $NS_APP rollout status deploy/payments --timeout=240s
  fi ;;

romper-probe)
  SVC="${ARG:-inventory}"
  if [ "$ACC" = inyectar ]; then
    log "Apuntando la readinessProbe de $SVC a un puerto inexistente (59999)"
    kubectl -n $NS_APP get deploy $SVC -o jsonpath='{.spec.template.spec.containers[0].readinessProbe.grpc.port}' > "$STATE/probe_port_$SVC"
    kubectl -n $NS_APP patch deploy $SVC --type=json -p '[{"op":"replace","path":"/spec/template/spec/containers/0/readinessProbe/grpc/port","value":59999}]'
    echo "Esperado: el pod nuevo nunca queda Ready ('Readiness probe failed ... connection refused'); rollout detenido sin tumbar las réplicas viejas."
  else
    P=$(cat "$STATE/probe_port_$SVC" 2>/dev/null); log "Restaurando probe de $SVC al puerto $P (o: helm rollback / rollout undo)"
    kubectl -n $NS_APP patch deploy $SVC --type=json -p "[{\"op\":\"replace\",\"path\":\"/spec/template/spec/containers/0/readinessProbe/grpc/port\",\"value\":$P}]"
    kubectl -n $NS_APP rollout status deploy/$SVC --timeout=240s
  fi ;;

detener-broker)
  B="${ARG:-ticketera-dual-0}"
  if [ "$ACC" = inyectar ]; then
    log "Deteniendo el broker $B (pausa del reconcile + eliminación del pod)"
    kubectl -n $NS_DATA annotate strimzipodset ticketera-dual strimzi.io/pause-reconciliation=true --overwrite 2>/dev/null || true
    kubectl -n $NS_DATA delete pod "$B" --grace-period=0 --force
    sleep 5; kubectl -n $NS_DATA get pods -l strimzi.io/cluster=ticketera
    echo "Esperado: RF=3/minISR=2 -> seguimos escribiendo con 2 brokers; ISR de particiones baja a 2 (UnderReplicated); el quórum KRaft sigue (2/3)."
  else
    kubectl -n $NS_DATA wait kafka/ticketera --for=condition=Ready --timeout=300s
  fi ;;

helm-defectuoso)
  REL="${ARG:-payments}"
  if [ "$ACC" = inyectar ]; then
    log "Desplegando $REL con una imagen que no existe (tag roto)"
    helm upgrade "$REL" "$FASE2/helm/$REL" -n $NS_APP --reuse-values --set image.tag=version-rota --timeout 60s --wait 2>&1 | tail -n 3
    helm history "$REL" -n $NS_APP | tail -n 3; kubectl -n $NS_APP get pods -l app.kubernetes.io/name=$REL
    echo "Esperado: ImagePullBackOff en el pod nuevo, los viejos siguen vivos. Arreglo:  helm rollback $REL 0 -n aplicacion"
  else log "helm rollback $REL"; helm rollback "$REL" 0 -n $NS_APP --wait --timeout 3m; helm history "$REL" -n $NS_APP | tail -n 4; fi ;;

latencia)
  SVC="${ARG:-inventory}"; MS="${LATENCIA_MS:-400}"
  if [ "$ACC" = inyectar ]; then
    POD=$(kubectl -n $NS_APP get pod -l app.kubernetes.io/name=$SVC -o jsonpath='{.items[0].metadata.name}')
    log "Agregando ${MS}ms de latencia de red a $POD (tc netem, contenedor efímero)"
    kubectl -n $NS_APP debug "$POD" --image=nicolaka/netshoot --profile=netadmin --target="$SVC" -q -- \
      sh -c "tc qdisc add dev eth0 root netem delay ${MS}ms 50ms && sleep 3600" >/dev/null 2>&1 &
    sleep 8; echo "$POD" > "$STATE/pod_latencia"
    echo "Esperado: sube p95/p99 en Grafana; el CB/bulkhead/deadline reacciona. Ver ./diagnostico.sh $SVC"
  else
    POD=$(cat "$STATE/pod_latencia" 2>/dev/null); log "Recreando $POD (elimina la regla netem)"; kubectl -n $NS_APP delete pod "$POD" --wait=false --ignore-not-found
    kubectl -n $NS_APP rollout status deploy/$SVC --timeout=240s
  fi ;;
*) echo "Caso desconocido: $CASO"; sed -n '2,7p' "$0"; exit 1 ;;
esac
