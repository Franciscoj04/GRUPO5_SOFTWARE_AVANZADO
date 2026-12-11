#!/usr/bin/env bash
# C06 - Muestrea CPU y memoria del contenedor con `docker stats` (~1 muestra/s)
# hasta que exista <stop_file>. La fase actual se lee de <phase_file>.
# Uso: muestrear-recursos.sh <lenguaje> <salida.csv> <phase_file> <stop_file>
# Columnas: ts_ms,fase,cpu_perc,mem_usage   (valores tal como los entrega docker)
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
lang=${1:?lenguaje}; csv=${2:?csv}; phase_file=${3:?phase_file}; stop_file=${4:?stop_file}

echo "ts_ms,fase,cpu_perc,mem_usage" > "$csv"
while [ ! -f "$stop_file" ]; do
  line=$(docker stats --no-stream --format '{{.CPUPerc}},{{.MemUsage}}' "ticketera-$lang" 2>/dev/null | tr -d '\r') || line=""
  if [ -n "$line" ]; then
    echo "$(now_ms),$(cat "$phase_file" 2>/dev/null || echo ?),$line" >> "$csv"
  fi
done
