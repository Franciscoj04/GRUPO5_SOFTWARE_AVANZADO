#!/usr/bin/env bash
# Verifica: vendidos/comprometidos <= 1000, ningún asiento con 2 reservas vivas, sin órdenes ni pagos duplicados.
set -euo pipefail; source "$(dirname "$0")/lib.sh"
EV="${1:-$(evento_id)}"; log "Verificación de cero sobreventa — evento $EV"
Q="$FASE2/tests/sql/verify_zero_oversell.sql"; OLD=22222222-2222-4222-8222-222222222222
# El .sql mezcla 3 BDs: se separa por los encabezados de sección (1-2 inventory, 3 monolito, 4 payments)
A=$(grep -n "^-- 3) BD DEL MONOLITO" "$Q" | cut -d: -f1); B=$(grep -n "^-- 4) BD DE PAYMENTS" "$Q" | cut -d: -f1)
echo "---- INVENTORY ----";  sed "s/$OLD/$EV/g" "$Q" | head -n $((A-2))      | psql_inv -P pager=off
echo "---- MONOLITO ----";   sed "s/$OLD/$EV/g" "$Q" | sed -n "$((A-1)),$((B-2))p" | psql_mon -P pager=off
echo "---- PAYMENTS ----";   sed "s/$OLD/$EV/g" "$Q" | tail -n +$((B-1))     | psql_pay -P pager=off
R=$(psql_inv -Atc "select count(*) from (select asiento_id from inventory.reservas where evento_id='$EV' and estado in ('ACTIVA','CONFIRMADA') group by 1 having count(*)>1) x")
C=$(psql_inv -Atc "select count(*) from inventory.asientos where evento_id='$EV' and estado in ('RESERVADO','VENDIDO')")
[ "$R" = "0" ] && [ "$C" -le 1000 ] && log "RESULTADO: OK — asientos con 2 dueños: $R, comprometidos: $C (<=1000)" \
  || { warn "RESULTADO: FALLA — duplicados=$R comprometidos=$C"; exit 1; }
