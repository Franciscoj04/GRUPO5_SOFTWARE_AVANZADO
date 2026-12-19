#!/usr/bin/env bash
# Funciones comunes de los scripts de calificación. Se usa con:  source "$(dirname "$0")/lib.sh"
export PATH="$HOME/bin:$PATH"
FASE2="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
STATE="$FASE2/.calificacion"; mkdir -p "$STATE"
EVID="$FASE2/docs/evidencias"; mkdir -p "$EVID"
NS_APP=aplicacion; NS_DATA=datos
log()  { printf '\n\033[1;36m[%s]\033[0m %s\n' "$(date +%H:%M:%S)" "$*"; }
warn() { printf '\033[1;33m%s\033[0m\n' "$*"; }
evento_id() { cat "$STATE/evento_id" 2>/dev/null || echo "22222222-2222-4222-8222-222222222222"; }
psql_inv() { kubectl -n "$NS_DATA" exec -i postgres-inventory-0 -- psql -U inventory -d inventory_db "$@"; }
psql_mon() { kubectl -n "$NS_DATA" exec -i postgres-monolito-0  -- psql -U ticketera -d ticketera_db "$@"; }
psql_pay() { kubectl -n "$NS_DATA" exec -i postgres-payments-0  -- psql -U payments  -d payments_db "$@"; }
PY=""; for c in python3 python py; do if "$c" -c 'import sys' >/dev/null 2>&1; then PY=$c; break; fi; done
py() { "$PY" "$@"; }
# port-forward en segundo plano; se cierra al salir del script que lo pidió
PF_PIDS=()
pf() { kubectl -n "$1" port-forward "svc/$2" "$3:$4" >/dev/null 2>&1 & PF_PIDS+=($!); sleep 2; }
cleanup_pf() { for p in "${PF_PIDS[@]:-}"; do [ -n "$p" ] && kill "$p" 2>/dev/null || true; done; }
trap cleanup_pf EXIT
PROM=http://localhost:19090
prom_q() { curl -s -G "$PROM/api/v1/query" --data-urlencode "query=$1"; }
