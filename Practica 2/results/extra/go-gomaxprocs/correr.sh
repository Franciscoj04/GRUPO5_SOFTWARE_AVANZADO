#!/usr/bin/env bash
# Compara Go por defecto vs GOMAXPROCS=1 (misma carga ghz que el escenario 1).
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../../../scripts/lib/common.sh"
d="$ROOT_DIR/results/extra/go-gomaxprocs"
for cfg in default gomaxprocs1; do
  compose down --remove-orphans >/dev/null 2>&1 || true
  if [ "$cfg" = gomaxprocs1 ]; then f=(-f docker-compose.yml -f results/extra/go-gomaxprocs/override.yml); else f=(-f docker-compose.yml); fi
  t0=$(now_ms); (cd "$ROOT_DIR" && docker compose "${f[@]}" up -d go >/dev/null 2>&1)
  wait_serving go "$t0" 60 >/dev/null
  echo "== $cfg: GOMAXPROCS en contenedor = $(docker inspect ticketera-go --format '{{range .Config.Env}}{{println .}}{{end}}' | grep -c GOMAXPROCS)"
  bash "$ROOT_DIR/benchmarks/ghz/constante.sh" go "$d/$cfg-calentamiento.json" 30s 100
  for r in 1 2; do bash "$ROOT_DIR/benchmarks/ghz/constante.sh" go "$d/$cfg-rep$r.json" 60s 100; done
done
compose down --remove-orphans >/dev/null 2>&1 || true
