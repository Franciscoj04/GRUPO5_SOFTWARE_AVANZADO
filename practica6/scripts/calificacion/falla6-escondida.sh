#!/usr/bin/env bash
# Falla 6: activa latencia o errores en un servicio al azar, sin decir cuál, para ensayar.
# Uso: falla6-escondida.sh romper|ver|revelar|corregir
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
  romper) A=($SERVICIOS); S=${A[RANDOM%3]}
          if ((RANDOM%2)); then V="FAULT_LATENCY_MS=1500"; else V="FAULT_ERROR_RATE=0.4"; fi
          kubectl set env "deploy/$S" -n $NS FAULT_ENABLED=true $V >/dev/null; kubectl rollout status "deploy/$S" -n $NS --timeout=180s >/dev/null
          echo "Falla activa. Búscala en Grafana (los síntomas tardan 1 o 2 minutos)."; hay_trafico;;
  ver) titulo "p95 por servicio (s)"; prom 'histogram_quantile(0.95, sum by (service, le) (rate(ticketera_request_duration_seconds_bucket[1m])))'
       titulo "Proporción de errores"; prom 'sum by (service) (rate(ticketera_request_errors_total[1m])) / sum by (service) (rate(ticketera_requests_total[1m]))'
       titulo "Logs con advertencias o errores"; loki '{namespace="ticketera", level=~"WARN|ERROR"}' 1m 5
       echo "Si suben Órdenes e Inventario juntos, el origen es Inventario.";;
  revelar) for s in $SERVICIOS; do echo "  $s: $(kubectl get deploy $s -n $NS -o jsonpath='{range .spec.template.spec.containers[0].env[*]}{.name}={.value} {end}')"; done;;
  corregir) for s in $SERVICIOS; do restaurar_servicio $s; done;;
  *) uso "romper|ver|revelar|corregir";;
esac
