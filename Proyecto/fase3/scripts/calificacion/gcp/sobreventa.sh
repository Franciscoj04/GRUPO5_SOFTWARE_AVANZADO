#!/usr/bin/env bash
# Muchas personas compran el MISMO asiento a la vez: solo una gana.   ./sobreventa.sh [30]
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
titulo "${1:-30} solicitudes simultáneas por un asiento"
comprar --mismo-asiento "${1:-30}" && ok "Un solo ganador" || mal "Resultado inesperado"
titulo "En la base: asientos con más de una reserva viva (debe ser 0)"
R=$(kubectl -n datos exec postgres-inventory-0 -- psql -U inventory -d inventory_db -Atc "select count(*) from (select asiento_id from inventory.reservas where estado in ('ACTIVA','CONFIRMADA') group by 1 having count(*)>1) x" | tr -d '\r')
[ "$R" = 0 ] && ok "0" || mal "$R asientos duplicados"
exit "$((${FALLAS:-0} > 0))"
