#!/usr/bin/env bash
# Migra payments.pagos del monolito (Fase 1) a payments_db (BD propia de Pagos). Idempotente.
#   SRC_DB_URL=postgresql://user:pass@host:5432/ticketera  \
#   DST_DB_URL=postgresql://user:pass@host:5432/payments_db \
#   ./scripts/migrate_fase1.sh
set -euo pipefail
: "${SRC_DB_URL:?define SRC_DB_URL (BD del monolito)}"
: "${DST_DB_URL:?define DST_DB_URL (payments_db)}"
cd "$(dirname "$0")/.."

COLS="id,event_id,orden_id,monto_centavos,moneda,estado,motivo,detalle,correlation_id,creado_en"

echo "[1/5] aplicando esquema en destino"
psql "$DST_DB_URL" -v ON_ERROR_STOP=1 -q -f src/main/resources/db/001_schema.sql

echo "[2/5] creando tabla de staging"
psql "$DST_DB_URL" -v ON_ERROR_STOP=1 -q -c \
  "DROP TABLE IF EXISTS payments.pagos_import; CREATE TABLE payments.pagos_import (LIKE payments.pagos);"

echo "[3/5] copiando filas origen -> staging"
psql "$SRC_DB_URL" -v ON_ERROR_STOP=1 -q -c \
  "\copy (SELECT $COLS FROM payments.pagos) TO STDOUT WITH (FORMAT csv)" \
  | psql "$DST_DB_URL" -v ON_ERROR_STOP=1 -q -c \
  "\copy payments.pagos_import ($COLS) FROM STDIN WITH (FORMAT csv)"

echo "[4/5] insertando sin duplicar y limpiando staging"
psql "$DST_DB_URL" -v ON_ERROR_STOP=1 -q -c \
  "INSERT INTO payments.pagos ($COLS) SELECT $COLS FROM payments.pagos_import ON CONFLICT DO NOTHING; DROP TABLE payments.pagos_import;"

echo "[5/5] validando (filas y suma de montos deben coincidir)"
SRC=$(psql "$SRC_DB_URL" -At -c "SELECT count(*), COALESCE(sum(monto_centavos),0) FROM payments.pagos")
DST=$(psql "$DST_DB_URL" -At -c "SELECT count(*), COALESCE(sum(monto_centavos),0) FROM payments.pagos")
echo "origen : $SRC   (filas|suma_centavos)"
echo "destino: $DST"
if [ "$SRC" != "$DST" ]; then
  echo "ATENCION: difieren (normal si destino ya tenia pagos nuevos de Fase 2)"; exit 1
fi
echo "OK: migracion validada"
