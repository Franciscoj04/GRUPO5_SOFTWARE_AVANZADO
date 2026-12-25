#!/usr/bin/env bash
# Provoca una alerta y espera a que se dispare. Requiere accesos.sh y trafico.sh.
# Uso: prueba-alerta.sh errores|latencia|reinicio|corregir
. "$(dirname "$0")/lib.sh"
esperar(){
  local i E; hay_trafico; echo "Esperando a $1 (máximo $2 min)..."
  for ((i=0;i<$2*4;i++)); do
    E="$(prom "max by (alertname, service, pod, alertstate) (ALERTS{alertname=\"$1\"})")"
    if grep -q firing <<<"$E"; then grep firing <<<"$E"; echo "DISPARADA a los $((i*15)) s. Discord avisa unos 30 s después."; return; fi
    sleep 15
  done; echo "No se disparó en $2 min. Revisa que haya tráfico."; exit 1; }
case "${1:-}" in
  errores)  kubectl set env deploy/pagos -n $NS FAULT_ENABLED=true FAULT_ERROR_RATE=0.5 >/dev/null
            echo "Pagos rechaza el 50 % de las órdenes."; esperar TasaDeErroresAlta 9;;
  latencia) kubectl set env deploy/inventario -n $NS FAULT_ENABLED=true FAULT_LATENCY_MS=1500 >/dev/null
            echo "Inventario tarda 1.5 s más."; esperar LatenciaP95Alta 6;;
  reinicio) kubectl exec deploy/inventario -n $NS -- sh -c 'kill 1'
            echo "Contenedor de Inventario terminado."; esperar PodReiniciando 3;;
  corregir) for s in pagos inventario; do restaurar_servicio $s; done;;
  *) uso "errores|latencia|reinicio|corregir";;
esac
