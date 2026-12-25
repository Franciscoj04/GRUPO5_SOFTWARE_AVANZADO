#!/usr/bin/env bash
# Tráfico continuo con k6 (2 h). Requiere accesos.sh en otra terminal.
# Uso: trafico.sh [porcentaje_de_pagos_rechazados]   (2 por defecto)
. "$(dirname "$0")/lib.sh"
curl -fs -m 5 localhost:8081/healthz >/dev/null || { echo "Primero ejecuta accesos.sh en otra terminal"; exit 1; }
exec k6 run -e "PORC_RECHAZO=${1:-2}" -e "DURACION=${DURACION:-2h}" k6/compras.js
