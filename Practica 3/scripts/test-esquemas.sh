#!/usr/bin/env bash
set -Eeuo pipefail

NAMESPACE="${NAMESPACE:-ticketera}"
REGISTRY_PORT="${REGISTRY_PORT:-18080}"
SUBJECT="${SUBJECT:-OrdenCreada-value}"
REQUIRE_CONSUMER="${REQUIRE_CONSUMER:-0}"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
PRACTICA_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
SCHEMA_DIR="$PRACTICA_DIR/schemas"
V1_SCHEMA="$SCHEMA_DIR/OrdenCreada.avsc"
V2_SCHEMA="$SCHEMA_DIR/OrdenCreada_v2.avsc"
RESPONSE_FILE="$(mktemp)"
PORT_FORWARD_PID=""
ORIGINAL_SCHEMA_VERSION=""

cleanup() {
  if [[ -n "$ORIGINAL_SCHEMA_VERSION" ]]; then
    kubectl set env deployment/productor -n "$NAMESPACE" "SCHEMA_VERSION=$ORIGINAL_SCHEMA_VERSION" >/dev/null 2>&1 || true
  fi
  if [[ -n "$PORT_FORWARD_PID" ]]; then
    kill "$PORT_FORWARD_PID" >/dev/null 2>&1 || true
  fi
  rm -f "$RESPONSE_FILE"
}
trap cleanup EXIT

die() {
  echo "ERROR: $*" >&2
  exit 1
}

schema_payload() {
  python3 - "$1" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as source:
    schema = json.load(source)
print(json.dumps({"schema": json.dumps(schema, separators=(",", ":"))}))
PY
}

register_schema() {
  local schema_file="$1"
  local payload
  local status
  payload="$(schema_payload "$schema_file")"
  status="$(curl -sS -o "$RESPONSE_FILE" -w "%{http_code}" \
    -X POST "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/subjects/${SUBJECT}/versions" \
    -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
    --data "$payload")"
  if [[ "$status" != 2* ]]; then
    echo "Respuesta del registry: $(cat "$RESPONSE_FILE")" >&2
    die "Apicurio rechazó inesperadamente $schema_file (HTTP $status)"
  fi
  python3 - "$RESPONSE_FILE" "$schema_file" <<'PY'
import json
import sys

body = json.load(open(sys.argv[1], encoding="utf-8"))
print(f"Registrado {sys.argv[2]}: schema id={body.get('id')}")
PY
}

echo "== Prueba de evolución Avro =="
kubectl wait --for=condition=Available deployment/apicurio-registry -n "$NAMESPACE" --timeout=120s
kubectl wait --for=condition=Available deployment/productor -n "$NAMESPACE" --timeout=180s

kubectl port-forward -n "$NAMESPACE" "svc/apicurio-registry" "${REGISTRY_PORT}:8080" >/dev/null 2>&1 &
PORT_FORWARD_PID=$!
for _ in {1..30}; do
  if curl -fsS "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/config" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/config" >/dev/null \
  || die "no se pudo acceder a Apicurio mediante port-forward"

echo "1) Registro de la versión 1"
register_schema "$V1_SCHEMA"

echo "2) Registro compatible de la versión 2 (metodoPago opcional con default null)"
register_schema "$V2_SCHEMA"

ORIGINAL_SCHEMA_VERSION="$(kubectl get deployment/productor -n "$NAMESPACE" -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="SCHEMA_VERSION")].value}')"
[[ -n "$ORIGINAL_SCHEMA_VERSION" ]] || ORIGINAL_SCHEMA_VERSION=1
echo "3) Publicación de un evento v2 a través de CrearOrden"
kubectl set env deployment/productor -n "$NAMESPACE" SCHEMA_VERSION=2 >/dev/null
kubectl rollout status deployment/productor -n "$NAMESPACE" --timeout=180s
ORDER_ID="orden-esquema-v2-$(date +%s)-$$"
kubectl exec -n "$NAMESPACE" deployment/productor -- \
  /usr/local/bin/productor publish \
  --addr=127.0.0.1:8080 \
  --orden-id="$ORDER_ID" \
  --asiento=A-1 \
  --monto=125.50 \
  --moneda=GTQ \
  --idempotency-key="idem-$ORDER_ID" \
  --metodo-pago=VISA

if kubectl get deployment/consumidor -n "$NAMESPACE" >/dev/null 2>&1; then
  kubectl rollout status deployment/consumidor -n "$NAMESPACE" --timeout=180s
  echo "Consumidor disponible: el evento v2 queda listo para ser leído con OrdenCreada v1."
elif [[ "$REQUIRE_CONSUMER" == "1" ]]; then
  die "no existe deployment/consumidor; ejecute esta prueba después de integrar el bloque del integrante 3"
else
  echo "AVISO: consumidor aún no desplegado; se verificaron registry, productor gRPC y publicación v2."
fi

echo "4) Intento de cambio incompatible: monto double -> string"
BAD_PAYLOAD="$(python3 - "$V1_SCHEMA" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as source:
    schema = json.load(source)
for field in schema["fields"]:
    if field["name"] == "monto":
        field["type"] = "string"
print(json.dumps({"schema": json.dumps(schema, separators=(",", ":"))}))
PY
)"
STATUS="$(curl -sS -o "$RESPONSE_FILE" -w "%{http_code}" \
  -X POST "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/subjects/${SUBJECT}/versions" \
  -H 'Content-Type: application/vnd.schemaregistry.v1+json' \
  --data "$BAD_PAYLOAD")"
if [[ "$STATUS" != "409" ]]; then
  echo "Respuesta inesperada: $(cat "$RESPONSE_FILE")" >&2
  die "el cambio incompatible no fue rechazado con HTTP 409 (fue $STATUS)"
fi
echo "OK: Apicurio rechazó el cambio incompatible con HTTP 409."
