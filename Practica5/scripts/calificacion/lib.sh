#!/usr/bin/env bash
# Funciones comunes. No se ejecuta directamente: lo cargan los demás scripts.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."      # raíz del repositorio

CLUSTER="${CLUSTER:-ticketera-cluster}"
CONTEXTO="kind-$CLUSTER"
JOB=ticketera
RELEASE=ticketera
CHART=Practica5/helm/ticketera
export HELM_DRIVER=configmap                      # las revisiones se guardan en ConfigMaps

k() { kubectl --context "$CONTEXTO" "$@"; }
h() { helm --kube-context "$CONTEXTO" "$@"; }
titulo() { printf '\n== %s\n' "$*"; }
error() { echo "ERROR: $*" >&2; exit 1; }
confirmar() { local r; read -r -p "$1 [s/N] " r; [[ "$r" =~ ^[sS]$ ]] || error "cancelado"; }

ambiente_valido() { [[ "$1" == staging || "$1" == produccion ]] || error "ambiente inválido: use staging o produccion"; }

# Ejecuta una petición autenticada dentro del pod de Jenkins; la contraseña no sale del pod.
en_jenkins() {
  MSYS_NO_PATHCONV=1 k exec -i -n jenkins jenkins-0 -c jenkins -- sh -c '
    set -e
    d=$(mktemp -d); trap "rm -rf $d" EXIT
    cat > "$d/entrada"
    printf "user = \"admin:%s\"\n" "$(cat /run/secrets/additional/chart-admin-password)" > "$d/auth"
    c=$(curl -sf -K "$d/auth" -c "$d/cookies" http://localhost:8080/crumbIssuer/api/json | sed "s/.*\"crumb\":\"\([^\"]*\)\".*/\1/")
    curl -s -K "$d/auth" -b "$d/cookies" -H "Jenkins-Crumb: $c" "$1" "$2@$d/entrada" "http://localhost:8080$3"
  ' sh "$@"
}

# Ejecuta en la consola de Jenkins el Groovy recibido por la entrada estándar.
groovy() {
  local salida; salida=$(en_jenkins --data-urlencode script /scriptText)
  if grep -qE '^(groovy|java|javax|jakarta|org|com|hudson|jenkins)\.[A-Za-z.$]*(Exception|Error)' <<<"$salida"; then
    echo "Jenkins respondió con un error: $(head -1 <<<"$salida")" >&2; return 1
  fi
  grep -v '^Result:' <<<"$salida" || true
}

url_repo() { git remote get-url origin | sed -E 's#^git@github.com:#https://github.com/#; s#https://[^/@]*@#https://#; s#\.git$##'; }

# rama_con_cambio <rama> <mensaje> <archivo> <expresión sed>
# Trabaja en una copia aparte (worktree) desde origin/develop: no toca los archivos abiertos.
rama_con_cambio() {
  local rama="$1" mensaje="$2" archivo="$3" cambio="$4" base; base=$(mktemp -d)
  git fetch -q origin develop
  git worktree add -q --no-track -b "$rama" "$base/copia" origin/develop
  LIMPIAR="$base"; trap 'git worktree remove --force "$LIMPIAR/copia" 2>/dev/null; rm -rf "$LIMPIAR"' EXIT
  sed -i -E "$cambio" "$base/copia/$archivo"
  if git -C "$base/copia" diff --quiet; then
    git worktree remove --force "$base/copia"; git branch -q -D "$rama"
    error "el cambio ya estaba aplicado o $archivo es distinto al esperado"
  fi
  git -C "$base/copia" --no-pager diff -U0
  confirmar "¿Crear el commit y subir la rama $rama?"
  git -C "$base/copia" commit -qam "$mensaje"
  git -C "$base/copia" push -q origin "$rama"
  echo "Rama subida: $rama"
}
