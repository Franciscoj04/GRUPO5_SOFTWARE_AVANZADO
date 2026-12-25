#!/usr/bin/env bash
# Falla 1: cambia el selector de un ServiceMonitor. Uso: falla1-servicemonitor.sh romper|ver|corregir [servicio]
. "$(dirname "$0")/lib.sh"; S="${2:-ordenes}"
case "${1:-}" in
  romper) kubectl patch servicemonitor "$S" -n $NS --type merge -p '{"spec":{"selector":{"matchLabels":{"app":"no-existe"}}}}'; esperar_target "$S" 0;;
  ver) titulo "Targets (deben ser 3)"; prom 'up{job=~"ordenes|inventario|pagos"}' | grep -oE 'job:[a-z]+|=> .*' | paste -sd' '
       titulo "Selectores"; kubectl get servicemonitor -n $NS -o custom-columns=NOMBRE:.metadata.name,SELECTOR:.spec.selector.matchLabels
       echo "Grafana > Explore > Prometheus: up{job=~\"ordenes|inventario|pagos\"}. El servicio sigue vivo (hay logs y trazas): lo que se perdió es la recolección.";;
  corregir) kubectl apply -f k8s/servicemonitors.yaml; esperar_target "$S" 1;;
  *) uso "romper|ver|corregir [ordenes|inventario|pagos]";;
esac
