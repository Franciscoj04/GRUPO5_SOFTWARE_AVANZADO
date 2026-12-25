#!/usr/bin/env bash
# Tráfico normal para que los paneles, los SLOs y el detector tengan datos.   ./trafico.sh [minutos=5]
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
titulo "${1:-5} minutos de consultas y compras (Ctrl+C para terminar)"
comprar --segundos "$((${1:-5} * 60))" --por-segundo 3 --compra-cada 5
