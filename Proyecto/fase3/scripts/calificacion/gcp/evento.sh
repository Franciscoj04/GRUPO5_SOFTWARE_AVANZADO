#!/usr/bin/env bash
# Crea un evento nuevo con 1,000 asientos libres (antes de una demostración o si se agotan).   ./evento.sh
set -euo pipefail; source "$(dirname "$0")/lib.sh"; conectar
bash "$FASE3/scripts/calificacion/reset-evento.sh"
titulo "Asientos por evento"; kubectl -n datos exec postgres-inventory-0 -- psql -U inventory -d inventory_db -Atc "select evento_id, estado, count(*) from inventory.asientos group by 1,2 order by 1,2"
