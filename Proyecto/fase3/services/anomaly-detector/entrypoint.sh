#!/bin/sh
set -eu

DATA_FILE="${DATA_FILE:-/data/calibracion.csv}"
export DATA_FILE
DATA_DIR="$(dirname "$DATA_FILE")"
mkdir -p "$DATA_DIR"
if [ ! -s "$DATA_FILE" ] && [ -s /app/calibracion.csv ]; then
  cp /app/calibracion.csv "$DATA_FILE"
fi

exec java -cp "/app/detector.jar:/app/lib/*" Detector "$@"
