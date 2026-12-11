#!/usr/bin/env bash
# C07 (parte 2): tiempo desde "compose up" hasta que el health check responde
# SERVING. Uso: medir-arranque.sh [repeticiones=3] [lenguajes...]
# Salida: results/raw/arranque.csv
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
reps=${1:-3}; shift || true
langs=("${@:-${LANGS[@]}}")
mkdir -p "$RESULTS_RAW"
out="$RESULTS_RAW/arranque.csv"
# Reemplaza solo las filas de los lenguajes que se vuelven a medir.
if [ -f "$out" ]; then
  for l in "${langs[@]}"; do sed -i "/^$l,/d" "$out"; done
else
  echo "lenguaje,repeticion,ms_hasta_serving" > "$out"
fi

for lang in "${langs[@]}"; do
  for rep in $(seq 1 "$reps"); do
    compose down --remove-orphans >/dev/null 2>&1 || true
    t0=$(now_ms)
    compose up -d "$lang" >/dev/null 2>&1
    if ms=$(wait_serving "$lang" "$t0" 120); then
      echo "$lang,$rep,$ms" | tee -a "$out"
    else
      echo "$lang,$rep,TIMEOUT" | tee -a "$out"
    fi
  done
done
compose down --remove-orphans >/dev/null 2>&1 || true
