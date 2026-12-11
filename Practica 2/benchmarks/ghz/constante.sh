#!/usr/bin/env bash
# C01 - Escenario ghz de carga constante: 100 solicitudes concurrentes, 60 s.
# Uso: constante.sh <lenguaje> <salida.json> [duracion=60s] [concurrencia=100]
# Variables: CALL (default ObtenerEvento | ListarEventos), CONNECTIONS (default 10)
# Para el calentamiento, el orquestador llama con duracion=30s y salida=/dev/null.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../../scripts/lib/common.sh"

lang=${1:?lenguaje (go|rust|dotnet|spring)}
out=${2:?archivo de salida .json}
dur=${3:-60s}
conc=${4:-100}
call=${CALL:-ObtenerEvento}
conns=${CONNECTIONS:-10}
port=${PORTS[$lang]:?lenguaje invalido}

cd "$ROOT_DIR"

# ObtenerEvento rota entre los 1000 ids (ghz recorre el arreglo en orden).
data="benchmarks/ghz/obtener-evento.data.json"
if [ ! -f "$data" ]; then
  { echo "["; for i in $(seq 1 1000); do
      printf '{"id":"evt-%04d"}' "$i"; [ "$i" -lt 1000 ] && echo ","; done; echo; echo "]"; } > "$data"
fi

if [ "$call" = "ObtenerEvento" ]; then
  data_args=(-D "$data")
else
  data_args=(-d '{}')
fi

ghz --insecure \
    --proto proto/evento.proto \
    --call "eventos.v1.EventoService.$call" \
    "${data_args[@]}" \
    -c "$conc" --connections "$conns" -z "$dur" --duration-stop wait \
    --format json -o "$(winpath "$out")" \
    "localhost:$port"
