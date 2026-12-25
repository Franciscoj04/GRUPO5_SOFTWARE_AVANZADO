#!/usr/bin/env bash
# Diagnóstico guiado del enunciado: latencia en Inventario -> alerta -> dashboard -> traza -> logs -> corrección.
# Requiere accesos.sh y trafico.sh. Con AUTO=1 no hace pausas.
. "$(dirname "$0")/lib.sh"
pausa(){ [ "${AUTO:-0}" = 1 ] || read -rp "  [Enter para continuar] " _; }
titulo "1. Activar latencia y esperar la alerta"; ./scripts/calificacion/prueba-alerta.sh latencia || exit 1; pausa
titulo "2. Dashboard: ¿qué servicio?  http://localhost:3000/d/p6-servicios-red"
prom 'histogram_quantile(0.95, sum by (service, le) (rate(ticketera_request_duration_seconds_bucket[2m])))'
echo "  Suben Inventario y Órdenes; Pagos no. Falta saber cuál es la causa."; pausa
titulo "3. Traza: ¿dónde se fue el tiempo?"; ./scripts/calificacion/prueba-traza.sh normal
echo "  inventario.reservar_asiento ocupa casi toda la compra: Órdenes solo espera."; pausa
titulo "4. Logs: ¿por qué?"; loki '{app="inventario", level="WARN"} |= "falla controlada"' 2m 2; pausa
titulo "5. Corregir"; restaurar_servicio inventario
echo "  El p95 vuelve a la normalidad en unos 2 minutos y Discord avisa RESOLVED."
