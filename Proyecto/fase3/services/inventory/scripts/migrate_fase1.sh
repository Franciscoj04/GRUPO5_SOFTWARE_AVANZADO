#!/usr/bin/env bash
set -euo pipefail

: "${SOURCE_DATABASE_URL:?Define SOURCE_DATABASE_URL para la base de Fase 1}"
: "${INVENTORY_DATABASE_URL:?Define INVENTORY_DATABASE_URL para la base propia de Inventario}"

dump_major="$(pg_dump --version | sed -E 's/.* ([0-9]+)\..*/\1/')"
source_major="$(psql "$SOURCE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT current_setting('server_version_num')::int / 10000")"
target_major="$(psql "$INVENTORY_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT current_setting('server_version_num')::int / 10000")"
if (( dump_major < source_major || dump_major > target_major )); then
  printf 'Versiones incompatibles: pg_dump=%s origen=%s destino=%s\n' \
    "$dump_major" "$source_major" "$target_major" >&2
  exit 1
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
migration_id="fase1-inventory-v1"

psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 -f "$root/migrations/001_schema.sql"
psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS inventory.data_migrations (
    migration_id TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
SQL

already_migrated="$(psql "$INVENTORY_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT EXISTS (SELECT 1 FROM inventory.data_migrations WHERE migration_id = '$migration_id')")"
if [[ "$already_migrated" == "t" ]]; then
  echo "La migración de Inventario desde Fase 1 ya fue aplicada; no se repite."
  exit 0
fi

target_counts="$(psql "$INVENTORY_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT (SELECT count(*) FROM inventory.asientos), (SELECT count(*) FROM inventory.reservas)")"
if [[ "$target_counts" != "0|0" ]]; then
  printf 'La base destino no está vacía (%s); no se importarán datos sobre un Inventario ya usado.\n' \
    "$target_counts" >&2
  exit 1
fi

pg_dump "$SOURCE_DATABASE_URL" \
  --data-only --no-owner --no-acl \
  --schema=inventory \
  --table=inventory.asientos \
  --table=inventory.reservas \
  | psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1
psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 -f "$root/migrations/002_seed_event_store.sql"

psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 <<'SQL'
SELECT 'asientos' AS entidad, count(*) AS filas FROM inventory.asientos
UNION ALL
SELECT 'reservas', count(*) FROM inventory.reservas;
SELECT aggregate_type, count(*) AS eventos
FROM inventory.event_store
GROUP BY aggregate_type
ORDER BY aggregate_type;
SQL

bash "$root/tests/inventory_migration.sh"
psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 -c \
  "INSERT INTO inventory.data_migrations (migration_id) VALUES ('$migration_id') ON CONFLICT DO NOTHING"
