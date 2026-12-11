#!/usr/bin/env bash
# Git Bash en Windows convierte "/bin/x" en rutas de Windows al llamar docker.
export MSYS_NO_PATHCONV=1

# Utilidades compartidas por los scripts de benchmarking.
# Se usa "source" desde otros scripts; no se ejecuta directamente.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="$ROOT_DIR/docker-compose.yml"
RESULTS_RAW="${RESULTS_RAW:-$ROOT_DIR/results/raw}"
RESULTS_SUMMARY="$ROOT_DIR/results/summary"
LANGS=(go rust dotnet spring)

# ghz y k6 pueden no estar en el PATH (instalacion local en Windows).
for d in "$HOME/tools/ghz" "/c/Program Files/k6"; do
  [ -d "$d" ] && PATH="$PATH:$d"
done
export PATH

check_deps() {
  local falta=0
  for c in docker ghz k6 python; do
    command -v "$c" >/dev/null 2>&1 || { echo "FALTA: $c" >&2; falta=1; }
  done
  docker info >/dev/null 2>&1 || { echo "FALTA: Docker no esta corriendo" >&2; falta=1; }
  return $falta
}

# Puerto publicado por cada servicio (debe coincidir con docker-compose.yml).
declare -A PORTS=([go]=50051 [rust]=50052 [dotnet]=50053 [spring]=50054)
declare -A IMAGES=(
  [go]=ticketera-eventos-go:1.0.0
  [rust]=ticketera-eventos-rust:1.0.0
  [dotnet]=ticketera-eventos-dotnet:1.0.0
  [spring]=ticketera-eventos-spring:1.0.0
)

# Ruta en formato Windows (C:/...) para programas .exe (ghz, k6); no-op en Linux.
winpath() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else echo "$1"; fi; }

compose() { (cd "$ROOT_DIR" && docker compose "$@"); }

# Milisegundos desde epoch (date +%s%3N funciona en Git Bash y Linux).
now_ms() { date +%s%3N; }

# Health check gRPC estandar (grpc.health.v1) via el grpc-health-probe que
# ya viene dentro de cada imagen. Sale con 0 solo si el estado es SERVING.
# Nota: incluye el costo de `docker exec` (igual para los 4 servicios).
health_serving() {
  local lang=$1 port=${PORTS[$1]}
  docker exec "ticketera-$lang" /bin/grpc-health-probe -addr=":$port" >/dev/null 2>&1
}

# Espera hasta SERVING y devuelve los ms transcurridos desde $2 (epoch ms).
# Uso: wait_serving <lenguaje> <t0_ms> [timeout_s]
wait_serving() {
  local lang=$1 t0=$2 timeout=${3:-120}
  local deadline=$(( $(now_ms) + timeout*1000 ))
  while [ "$(now_ms)" -lt "$deadline" ]; do
    if health_serving "$lang"; then
      echo $(( $(now_ms) - t0 )); return 0
    fi
    sleep 0.02
  done
  return 1
}
