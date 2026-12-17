#!/usr/bin/env bash
# Funciones comunes de los scripts de calificación. Se usa con: source "$(dirname "$0")/lib.sh"
set -Eeuo pipefail
export MSYS_NO_PATHCONV=1   # Git Bash (Windows) no debe reescribir rutas como /opt/kafka/...

NAMESPACE="${NAMESPACE:-ticketera}"
BROKER_POD="${BROKER_POD:-ticketera-kafka-dual-role-0}"
KAFKA_BIN="${KAFKA_BIN:-/opt/kafka/bin}"
REGISTRY_PORT="${REGISTRY_PORT:-18081}"
LIB_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
PRACTICA_DIR="$(cd -- "$LIB_DIR/../.." && { pwd -W 2>/dev/null || pwd; })"   # pwd -W: ruta C:/... en Git Bash (kubectl.exe no entiende /c/...)
PF_PID=""

k() { kubectl -n "$NAMESPACE" "$@"; }
redis() { k exec deploy/redis -- redis-cli "$@" | tr -d '\r'; }

titulo()  { printf '\n\033[1;36m== %s ==\033[0m\n' "$*"; }
paso()    { printf '\033[1;33m-> %s\033[0m\n' "$*"; }
ok()      { printf '\033[1;32mOK: %s\033[0m\n' "$*"; }
falla()   { printf '\033[1;31mFALLA: %s\033[0m\n' "$*" >&2; }
explica() { printf '   \033[0;37m%s\033[0m\n' "$*"; }
cmd()     { printf '   \033[0;35m$ %s\033[0m\n' "$*"; }

cleanup_lib() { [[ -n "$PF_PID" ]] && kill "$PF_PID" >/dev/null 2>&1 || true; }
trap cleanup_lib EXIT

# publicar <ordenId> [asiento] [monto] [idempotencyKey] [metodoPago]
publicar() {
  local orden="$1" asiento="${2:-A-1}" monto="${3:-100}" idem="${4:-idem-$1}" metodo="${5:-}"
  k exec deploy/productor -- /usr/local/bin/productor publish --addr=127.0.0.1:8080 \
    --orden-id="$orden" --asiento="$asiento" --monto="$monto" --moneda=GTQ \
    --idempotency-key="$idem" ${metodo:+--metodo-pago="$metodo"}
}

# esperar_clave <idempotencyKey> <estado> [segundos]
esperar_clave() {
  local key="$1" estado="$2" t="${3:-90}"
  for _ in $(seq 1 "$t"); do
    [[ "$(redis GET "idem:$key")" == "$estado" ]] && return 0
    sleep 1
  done
  return 1
}

# Suma de offsets finales de un tópico (= mensajes publicados históricamente).
offsets_topico() {
  k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-get-offsets.sh" \
    --bootstrap-server localhost:9092 --topic "$1" --time -1 2>/dev/null \
    | awk -F: '{s+=$3} END {print s+0}'
}

esperar_deploy() { k wait --for=condition=Available "deployment/$1" --timeout="${2:-180s}" >/dev/null; }

esperar_broker() {
  paso "Esperando a que el broker $BROKER_POD vuelva a estar Ready..."
  for _ in $(seq 1 120); do
    if k get pod "$BROKER_POD" >/dev/null 2>&1 && k wait --for=condition=Ready "pod/$BROKER_POD" --timeout=10s >/dev/null 2>&1; then
      return 0
    fi
    sleep 3
  done
  return 1
}

registry_pf() {
  kubectl -n "$NAMESPACE" port-forward svc/apicurio-registry "${REGISTRY_PORT}:8080" >/dev/null 2>&1 &
  PF_PID=$!
  for _ in $(seq 1 30); do
    curl -fsS "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/config" >/dev/null 2>&1 && return 0
    sleep 1
  done
  falla "no se pudo acceder a Apicurio con port-forward"; return 1
}

# registrar_schema <subject> <json-del-esquema-en-una-linea>  -> imprime "HTTP <código> <cuerpo>"
registrar_schema() {
  local subject="$1" schema="$2" escapado
  escapado="$(printf '%s' "$schema" | sed 's/\\/\\\\/g; s/"/\\"/g')"
  curl -sS -w ' [HTTP %{http_code}]' -X POST \
    "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/subjects/${subject}/versions" \
    -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
    --data "{\"schema\":\"${escapado}\"}"
  echo
}

schema_compacto() { tr -d '\r\n' < "$1" | sed -E 's/[[:space:]]+/ /g'; }
