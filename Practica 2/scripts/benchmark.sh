#!/usr/bin/env bash
# C03 / C04 / C06 / C08 - Orquestador de la bateria completa.
# Uso: benchmark.sh [lenguaje ...]        (sin argumentos: los 4, uno a la vez)
#
# Por lenguaje: levanta SOLO ese servicio y ejecuta
#   reposo -> calentamiento ghz -> 3 reps ghz -> reinicio ->
#   calentamiento k6 -> 3 reps k6
# guardando todo en results/raw/<lenguaje>/ y muestreando CPU/memoria.
#
# Variables (valores del enunciado por defecto):
#   REPS=3  WARMUP_S=30  DURATION=60  CONC=100  RAMP=60s HOLD=30s DOWN=10s
#   IDLE_S=15  PAUSE_S=5  SKIP_STATIC=0  QUICK=1 (prueba de humo, NO es medicion)
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ "${QUICK:-0}" = "1" ]; then
  export RESULTS_RAW="${RESULTS_RAW:-$here/../results/smoke/raw}"
  REPS=${REPS:-1}; WARMUP_S=${WARMUP_S:-5}; DURATION=${DURATION:-5}
  RAMP=${RAMP:-5s}; HOLD=${HOLD:-3s}; DOWN=${DOWN:-2s}; IDLE_S=${IDLE_S:-4}; PAUSE_S=${PAUSE_S:-1}
  STATIC_REPS=1
fi
source "$here/lib/common.sh"
REPS=${REPS:-3}; WARMUP_S=${WARMUP_S:-30}; DURATION=${DURATION:-60}; CONC=${CONC:-100}
RAMP=${RAMP:-60s}; HOLD=${HOLD:-30s}; DOWN=${DOWN:-10s}
IDLE_S=${IDLE_S:-15}; PAUSE_S=${PAUSE_S:-5}; STATIC_REPS=${STATIC_REPS:-3}
SEL=("$@"); [ ${#SEL[@]} -gt 0 ] || SEL=("${LANGS[@]}")

check_deps || exit 1
for l in "${SEL[@]}"; do [ -n "${PORTS[$l]:-}" ] || { echo "lenguaje invalido: $l" >&2; exit 1; }; done
mkdir -p "$RESULTS_RAW"
log() { echo "[$(date +%H:%M:%S)] $*"; }

SAMP_PID=""
detener_muestreo() {
  if [ -n "$SAMP_PID" ]; then
    touch "$STOP_FILE"; wait "$SAMP_PID" 2>/dev/null || true; SAMP_PID=""
  fi
}
limpiar() { detener_muestreo; compose down --remove-orphans >/dev/null 2>&1 || true; }
trap limpiar EXIT

fase() { echo "$1" > "$PHASE_FILE"; log "  fase: $1"; }

levantar() {
  local lang=$1
  compose down --remove-orphans >/dev/null 2>&1 || true
  local t0; t0=$(now_ms)
  compose up -d "$lang" >/dev/null
  wait_serving "$lang" "$t0" 120 >/dev/null || { echo "ERROR: $lang no llego a SERVING" >&2; exit 1; }
}

medir_lenguaje() {
  local lang=$1 d="$RESULTS_RAW/$1" port=${PORTS[$1]}
  rm -rf "$d"; mkdir -p "$d"
  PHASE_FILE="$d/.fase"; STOP_FILE="$d/.stop"; echo inicio > "$PHASE_FILE"
  log "=== $lang (puerto $port) ==="

  levantar "$lang"
  bash "$here/muestrear-recursos.sh" "$lang" "$d/stats.csv" "$PHASE_FILE" "$STOP_FILE" &
  SAMP_PID=$!

  fase reposo; sleep "$IDLE_S"

  # --- Escenario 1: carga constante (ghz) ---
  fase calentamiento-ghz
  bash "$here/../benchmarks/ghz/constante.sh" "$lang" "$d/ghz-calentamiento.json" "${WARMUP_S}s" "$CONC"
  for rep in $(seq 1 "$REPS"); do
    fase "ghz-rep$rep"
    bash "$here/../benchmarks/ghz/constante.sh" "$lang" "$d/ghz-rep$rep.json" "${DURATION}s" "$CONC"
    fase pausa; sleep "$PAUSE_S"
  done

  # --- Escenario 2: venta flash (k6), tras reiniciar el servicio ---
  fase reinicio
  levantar "$lang"
  local k6args=(-e "TARGET=localhost:$port" -e "RAMP=$RAMP" -e "HOLD=$HOLD" -e "DOWN=$DOWN")
  fase calentamiento-k6
  k6 run --quiet "${k6args[@]}" -e WARMUP=1 -e "WARMUP_DUR=${WARMUP_S}s" \
     --summary-export "$(winpath "$d/k6-calentamiento.json")" "$(winpath "$here/../benchmarks/k6/venta-flash.js")" \
     > "$d/k6-calentamiento.log" 2>&1
  for rep in $(seq 1 "$REPS"); do
    fase "k6-rep$rep"
    k6 run --quiet "${k6args[@]}" \
       --summary-export "$(winpath "$d/k6-rep$rep.json")" "$(winpath "$here/../benchmarks/k6/venta-flash.js")" \
       > "$d/k6-rep$rep.log" 2>&1
    fase pausa; sleep "$PAUSE_S"
  done

  fase fin
  detener_muestreo
  rm -f "$PHASE_FILE" "$STOP_FILE"
  compose down --remove-orphans >/dev/null 2>&1 || true
  log "=== $lang listo: $d ==="
}

bash "$here/entorno.sh" > "$RESULTS_RAW/entorno.txt"
if [ "${SKIP_STATIC:-0}" != "1" ]; then
  log "Medidas estaticas (imagen y arranque)"
  bash "$here/medir-imagen.sh" >/dev/null
  bash "$here/medir-arranque.sh" "$STATIC_REPS" "${SEL[@]}" >/dev/null
fi
for lang in "${SEL[@]}"; do medir_lenguaje "$lang"; done
log "Bateria completa. Resultados crudos en: $RESULTS_RAW"
