#!/usr/bin/env bash
# Prueba de concurrencia: N solicitudes simultáneas sobre el mismo asiento; solo una debe ganar.
# Requisito: `docker compose up -d` corriendo en esta carpeta.
# Uso: ./tests/concurrencia.sh            (200 solicitudes, zona GENERAL)
#      SOLICITUDES=500 ZONA_ID=VIP ./tests/concurrencia.sh
set -euo pipefail
cd "$(dirname "$0")/.."

CID=$(docker compose ps -q monolito)
[ -n "$CID" ] || { echo "El monolito no está corriendo (docker compose up -d)"; exit 2; }
RED=$(docker inspect "$CID" --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}')

export MSYS_NO_PATHCONV=1
docker build -q --target builder -t ticketera-pruebas . >/dev/null
docker run --rm --network "$RED" \
  -e GRPC_ADDR=monolito:50051 -e KEYCLOAK_URL=http://keycloak:8080 \
  -e SOLICITUDES="${SOLICITUDES:-200}" -e ZONA_ID="${ZONA_ID:-GENERAL}" \
  -e USUARIOS="${USUARIOS:-comprador1,admin1}" -e PASSWORD="${PASSWORD:-1234}" \
  ticketera-pruebas go run ./cmd/prueba-concurrencia
