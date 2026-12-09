#!/usr/bin/env bash
set -u

# Pruebas de Persona C. No imprime secretos ni tokens completos.
cd "$(dirname "$0")/../.."

if [ -f .env ]; then
  set -a
  . ./.env
  set +a
fi

KC_URL="${KC_HOSTNAME:-http://localhost:8080}"
REALM_URL="$KC_URL/realms/${REALM_NAME:-ticketera}"
TOKEN_URL="$REALM_URL/protocol/openid-connect/token"
GRPC_ADDR="${GRPC_TEST_ADDR:-localhost:${CATALOGO_GRPC_PORT:-50051}}"
PROTO_DIR="$(pwd)/proto"
PROTO_FILE="catalogo.proto"
SECRETO_REPORTES="${REPORTES_CLIENT_SECRET:?Falta REPORTES_CLIENT_SECRET en .env}"
PASS_COMPRADOR="${TEST_COMPRADOR_PASSWORD:?Falta TEST_COMPRADOR_PASSWORD en .env}"

ok=0
fallos=0

pass() {
  printf '  [OK]    %s\n' "$1"
  ok=$((ok + 1))
}

fail() {
  printf '  [FALLO] %s\n' "$1"
  fallos=$((fallos + 1))
}

token_from_response() {
  sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p'
}

request_token() {
  local client="$1"
  local secret="$2"
  shift 2
  curl -fsS -X POST "$TOKEN_URL" \
    -u "$client:$secret" \
    -d grant_type=client_credentials "$@" 2>/dev/null | token_from_response
}

request_user_token() {
  local client="$1"
  local user="$2"
  local password="$3"
  curl -fsS -X POST "$TOKEN_URL" \
    -d grant_type=password \
    -d "client_id=$client" \
    -d "username=$user" \
    -d "password=$password" 2>/dev/null | token_from_response
}

call_catalogo() {
  local method="$1"
  local token="${2:-}"
  local data="${3-}"
  if [ -z "$data" ]; then
    data='{}'
  fi
  local args=(
    -plaintext
    -import-path "$PROTO_DIR"
    -proto "$PROTO_FILE"
    -max-time 8
    -d "$data"
  )
  if [ -n "$token" ]; then
    args+=( -H "authorization: Bearer $token" )
  fi
  grpcurl "${args[@]}" "$GRPC_ADDR" "$method" 2>&1
}

expect_status() {
  local label="$1"
  local expected="$2"
  shift 2
  local output
  output=$("$@")
  if printf '%s\n' "$output" | grep -qi "$expected"; then
    pass "$label ($expected)"
  else
    fail "$label: se esperaba $expected; respuesta: $(printf '%s' "$output" | tr '\n' ' ' | cut -c1-180)"
  fi
}

echo "== Pruebas gRPC de autorización =="

TOKEN_REPORTES=$(request_token "${REPORTES_CLIENT_ID:-reportes-service}" "$SECRETO_REPORTES")
if [ -z "$TOKEN_REPORTES" ]; then
  fail "Client Credentials no obtuvo token para reportes-service"
else
  if call_catalogo "ticketera.catalogo.v1.CatalogoService/ListarEventos" "$TOKEN_REPORTES" '{}' >/tmp/reportes-grpc-success.out; then
    pass "éxito: reportes-service lista eventos"
  else
    fail "éxito: reportes-service no pudo listar eventos"
  fi
fi

expect_status "sin token" "Unauthenticated" \
  call_catalogo "ticketera.catalogo.v1.CatalogoService/ListarEventos" "" '{}'

if [ -n "${TOKEN_VENCIDO:-}" ]; then
  expect_status "token vencido" "Unauthenticated" \
    call_catalogo "ticketera.catalogo.v1.CatalogoService/ListarEventos" "$TOKEN_VENCIDO" '{}'
else
  printf '  [INFO]  token vencido: exporta TOKEN_VENCIDO con un JWT Keycloak ya vencido para ejecutarlo por grpcurl\n'
fi

TOKEN_SIN_AUD=$(request_user_token "ticketera-sin-audiencia" "comprador1" "$PASS_COMPRADOR")
if [ -z "$TOKEN_SIN_AUD" ]; then
  fail "no se obtuvo token de prueba sin audiencia"
else
  expect_status "audiencia incorrecta" "Unauthenticated" \
    call_catalogo "ticketera.catalogo.v1.CatalogoService/ListarEventos" "$TOKEN_SIN_AUD" '{}'
fi

TOKEN_COMPRADOR=$(request_user_token "ticketera-web" "comprador1" "$PASS_COMPRADOR")
if [ -z "$TOKEN_COMPRADOR" ]; then
  fail "comprador1 no obtuvo token para la prueba de rol"
else
  expect_status "rol insuficiente" "PermissionDenied" \
    call_catalogo "ticketera.catalogo.v1.CatalogoService/CrearEvento" "$TOKEN_COMPRADOR" '{}'
fi

rm -f /tmp/reportes-grpc-success.out
echo "RESUMEN: $ok correctas, $fallos fallidas"
[ "$fallos" -eq 0 ]
