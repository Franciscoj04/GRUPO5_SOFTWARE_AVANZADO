#!/usr/bin/env bash
# C07 (parte 1): tamano final de cada imagen -> results/raw/imagenes.csv
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
mkdir -p "$RESULTS_RAW"
out="$RESULTS_RAW/imagenes.csv"
echo "lenguaje,imagen,bytes,mb" > "$out"
for lang in "${LANGS[@]}"; do
  bytes=$(docker image inspect "${IMAGES[$lang]}" --format '{{.Size}}')
  mb=$(awk -v b="$bytes" 'BEGIN{printf "%.1f", b/1000000}')
  echo "$lang,${IMAGES[$lang]},$bytes,$mb" >> "$out"
done
cat "$out"
