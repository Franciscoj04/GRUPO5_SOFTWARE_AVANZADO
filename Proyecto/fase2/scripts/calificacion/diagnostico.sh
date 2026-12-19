#!/usr/bin/env bash
# Primer vistazo ante cualquier falla: qué está mal, por qué y dónde. Uso: ./diagnostico.sh [servicio]
set -uo pipefail; source "$(dirname "$0")/lib.sh"
log "Nodos";            kubectl get nodes -o wide
log "Pods NO sanos (todos los ns)"; kubectl get pods -A --no-headers | awk '$4!="Running" && $4!="Completed" || $3 ~ /^0\//{print}' | grep -v "Completed" || echo "(ninguno)"
log "Reinicios altos"; kubectl get pods -A --no-headers | awk '$5+0>=3{print}' || true
log "Aplicaciones"; kubectl -n $NS_APP get deploy,hpa,pdb
log "Releases Helm"; helm list -A; helm history payments -n $NS_APP 2>/dev/null | tail -n 4 || true
log "Kafka";  kubectl -n $NS_DATA get kafka,pods -l strimzi.io/cluster=ticketera 2>/dev/null | head -n 15
log "Eventos recientes (Warning)"; kubectl get events -A --field-selector type=Warning --sort-by=.lastTimestamp 2>/dev/null | tail -n 12
S="${1:-}"
if [ -n "$S" ]; then
  log "Describe + logs de $S"; kubectl -n $NS_APP describe deploy/$S | tail -n 25
  kubectl -n $NS_APP logs deploy/$S --tail=40 2>&1 | tail -n 40
fi
echo; echo "Siguientes pasos: kubectl -n aplicacion describe pod <pod> | logs <pod> --previous | rollout undo | helm rollback <rel> 0 | Grafana http://localhost:32001"
