#!/usr/bin/env bash
# Crea un EVENTO NUEVO de 1,000 asientos (UUID nuevo) para cada corrida de venta flash. No hace falta borrar datos:
# cada corrida parte con 1,000 asientos LIBRES. Guarda el id en .calificacion/evento_id
set -euo pipefail; source "$(dirname "$0")/lib.sh"
OLD=22222222-2222-4222-8222-222222222222
NEW=$(py -c "import uuid;print(uuid.uuid4())")
SQL="$FASE2/tests/sql/seed_flash_sale_1000.sql"
L=$(grep -n "PARTE B" "$SQL" | cut -d: -f1)
sed "s/$OLD/$NEW/g" "$SQL" | head -n $((L-2))       | psql_mon -v ON_ERROR_STOP=1 -q >/dev/null
sed "s/$OLD/$NEW/g" "$SQL" | tail -n +$((L-1))      | psql_inv -v ON_ERROR_STOP=1 -q | tail -n 6
echo "$NEW" > "$STATE/evento_id"
log "Evento listo: $NEW (1,000 asientos LIBRES)"
