#!/usr/bin/env bash
# Funciones comunes. Se usa con:  source "$(dirname "$0")/lib.sh"
FASE3="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
export KUBECONFIG="$HOME/.kube/ticketera-calificacion"   # túnel propio de estos scripts
ESTADO="$FASE3/.calificacion"; mkdir -p "$ESTADO"
APP=aplicacion; PLAT=plataforma
PY=""; for c in python python3; do "$c" -c 'print(1)' >/dev/null 2>&1 && PY=$c && break; done

titulo() { printf '\n\033[1;36m== %s\033[0m\n' "$*"; }
ok()     { printf '\033[1;32m  OK  \033[0m %s\n' "$*"; }
mal()    { printf '\033[1;31m FALLA\033[0m %s\n' "$*"; FALLAS=$((${FALLAS:-0}+1)); }
nota()   { printf '\033[1;33m  >>  \033[0m %s\n' "$*" >&2; }
ver()    { printf '\033[0;90m$ %s\033[0m\n' "$*"; "$@"; }   # muestra el comando para explicarlo y lo ejecuta

# Asegura el túnel al API; usa el primer control-plane encendido (cp-1 puede ser la VM apagada).
conectar() {
  kubectl --request-timeout=6s get ns default >/dev/null 2>&1 && return 0
  local n z
  read -r n z < <(gcloud compute instances list --filter='labels.rol=control-plane AND status=RUNNING' --format='value(name,zone.basename())' --sort-by=name | tr -d '\r' | head -1)
  [ -n "${n:-}" ] || { echo "No hay ningún control-plane encendido: ./vm.sh corregir" >&2; exit 1; }
  nota "Abriendo el túnel por $n"
  # Puerto nuevo cada vez: un túnel hacia una VM apagada sigue ocupando el suyo.
  nohup "$FASE3/scripts/gcp/tunel.sh" "$n" "$z" "$((6500 + RANDOM % 400))" "$KUBECONFIG" >"$ESTADO/tunel.log" 2>&1 &
  for _ in $(seq 15); do sleep 2; kubectl --request-timeout=6s get ns default >/dev/null 2>&1 && return 0; done
  echo "No se pudo conectar; ver $ESTADO/tunel.log" >&2; exit 1
}

secreto() { kubectl -n "$1" get secret "$2" -o "jsonpath={.data.$3}" | base64 -d; }
cargar_host() {
  PUBLIC_HOST="$(kubectl -n $PLAT get ingress ticketera -o jsonpath='{.spec.rules[0].host}')"
  DEMO_PASSWORD="$(secreto $PLAT keycloak-admin DEMO_PASSWORD)"; export PUBLIC_HOST DEMO_PASSWORD
}
prom() { "$FASE3/scripts/gcp/prom.sh" "$@"; }
valor() { prom "$1" 2>/dev/null | head -1 | awk '{print $1}'; }
comprar() { PYTHONIOENCODING=utf-8 "$PY" "$FASE3/scripts/gcp/compra.py" "$@"; }
psql_mon() { kubectl -n datos exec -i postgres-monolito-0 -- psql -U ticketera -d ticketera_db -At "$@"; }
keycloak() { KC_PASSWORD="$(secreto $PLAT keycloak-admin KEYCLOAK_ADMIN_PASSWORD)" "$PY" "$FASE3/scripts/calificacion/gcp/keycloak.py" "$@"; }
