#!/usr/bin/env bash
# Un despliegue malo y su reversión con Helm.   ./rollback.sh romper | diagnosticar | corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar
case "${1:-}" in
romper) titulo "Desplegando una versión que no existe"; helm upgrade payments "$FASE3/helm/payments" -n $APP --reuse-values --set-string image.tag=no-existe >/dev/null && ok "Desplegada; los pods nuevos no arrancan" ;;
diagnosticar)
  titulo "1. Pods"; ver kubectl -n $APP get pods -l app.kubernetes.io/name=payments
  titulo "2. Motivo"; kubectl -n $APP get events --field-selector type=Warning --sort-by=.lastTimestamp | grep -i payments | tail -3 | cut -c1-220
  titulo "3. Historial"; ver helm history payments -n $APP --max 5
  nota "Los pods viejos siguen atendiendo: maxUnavailable=0." ;;
corregir) titulo "Volviendo a la revisión anterior"; ver helm rollback payments -n $APP --wait --timeout 4m; ver helm history payments -n $APP --max 3
  nota "Con Jenkins: Build with Parameters → ROLLBACK_RELEASE=payments" ;;
*) sed -n 2p "$0" ;;
esac
