#!/usr/bin/env bash
set -euo pipefail

: "${SOURCE_DATABASE_URL:?Define SOURCE_DATABASE_URL}"
: "${INVENTORY_DATABASE_URL:?Define INVENTORY_DATABASE_URL}"

source_counts="$(psql "$SOURCE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT (SELECT count(*) FROM inventory.asientos), (SELECT count(*) FROM inventory.reservas)")"
target_counts="$(psql "$INVENTORY_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT (SELECT count(*) FROM inventory.asientos), (SELECT count(*) FROM inventory.reservas)")"
source_states="$(psql "$SOURCE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT 'seat:' || estado || ':' || count(*) FROM inventory.asientos GROUP BY estado UNION ALL SELECT 'reservation:' || estado || ':' || count(*) FROM inventory.reservas GROUP BY estado ORDER BY 1")"
target_states="$(psql "$INVENTORY_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c \
  "SELECT 'seat:' || estado || ':' || count(*) FROM inventory.asientos GROUP BY estado UNION ALL SELECT 'reservation:' || estado || ':' || count(*) FROM inventory.reservas GROUP BY estado ORDER BY 1")"

if [[ "$source_counts" != "$target_counts" || "$source_states" != "$target_states" ]]; then
  printf 'Datos diferentes: Fase 1=(%s; %s) Inventario=(%s; %s)\n' \
    "$source_counts" "$source_states" "$target_counts" "$target_states" >&2
  exit 1
fi

psql "$INVENTORY_DATABASE_URL" -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM inventory.asientos
        GROUP BY evento_id, zona_id, fila, numero
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'Asientos duplicados por función/zona/fila/número';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM inventory.reservas
        WHERE estado IN ('ACTIVA','CONFIRMADA')
        GROUP BY asiento_id
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'Más de una reserva activa/confirmada por asiento';
    END IF;

    IF (SELECT count(DISTINCT aggregate_id) FROM inventory.event_store WHERE aggregate_type = 'seat')
       <> (SELECT count(*) FROM inventory.asientos) THEN
        RAISE EXCEPTION 'El event store no tiene snapshot para cada asiento';
    END IF;

    IF (SELECT count(DISTINCT aggregate_id) FROM inventory.event_store WHERE aggregate_type = 'reservation')
       <> (SELECT count(*) FROM inventory.reservas) THEN
        RAISE EXCEPTION 'El event store no tiene snapshot para cada reserva';
    END IF;
END
$$;

DO $$
DECLARE
    asiento inventory.asientos%ROWTYPE;
    asiento_prueba_id UUID := gen_random_uuid();
BEGIN
    SELECT * INTO asiento FROM inventory.asientos ORDER BY id LIMIT 1;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'No hay asientos para validar funciones independientes';
    END IF;

    INSERT INTO inventory.asientos (id, evento_id, zona_id, fila, numero)
    VALUES (asiento_prueba_id, gen_random_uuid(), asiento.zona_id, asiento.fila, asiento.numero);
    DELETE FROM inventory.asientos WHERE id = asiento_prueba_id;
END
$$;
SELECT 'Migración de Inventario validada' AS resultado;
SQL
