#!/usr/bin/env bash
# Ensayo automático: para cada falla -> inyecta, espera, muestra el síntoma, restaura y confirma que el sistema se recupera.
# Úsalo ANTES de la calificación para practicar. Uso: ./ensayo.sh [caso ...]   (sin args = todos)
set -uo pipefail; HERE="$(cd "$(dirname "$0")" && pwd)"; source "$HERE/lib.sh"
CASOS=("$@"); [ ${#CASOS[@]} -eq 0 ] && CASOS=(borrar-pods-pagos romper-secret romper-probe helm-defectuoso detener-broker latencia drenar-nodo)
OUT="$EVID/ensayo-fallas-$(date +%Y%m%d-%H%M%S).txt"
{
for c in "${CASOS[@]}"; do
  echo; echo "################ CASO: $c ################"
  "$HERE/falla.sh" "$c" inyectar
  sleep "${ESPERA:-25}"
  echo "--- síntoma ---"
  kubectl -n $NS_APP get pods --no-headers | awk '{print $1,$2,$3,$4}'
  kubectl -n $NS_DATA get pods --no-headers | grep -E "dual|postgres|redis" | awk '{print $1,$2,$3}'
  kubectl get events -A --field-selector type=Warning --sort-by=.lastTimestamp 2>/dev/null | tail -n 4
  echo "--- restaurando ---"
  "$HERE/falla.sh" "$c" restaurar
  kubectl -n $NS_APP rollout status deploy/payments deploy/inventory deploy/monolito --timeout=240s 2>/dev/null || for d in payments inventory monolito; do kubectl -n $NS_APP rollout status deploy/$d --timeout=240s; done
  echo "--- sistema sano ---"; kubectl -n $NS_APP get deploy
done
} 2>&1 | tee "$OUT"
echo; echo "Evidencia: $OUT"
