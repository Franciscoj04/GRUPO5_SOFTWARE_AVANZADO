#!/usr/bin/env bash
# Falla 3: cambia el endpoint OTLP de un servicio. Uso: falla3-otlp.sh romper|ver|corregir [servicio]
. "$(dirname "$0")/lib.sh"; S="${2:-inventario}"
case "${1:-}" in
  romper) kubectl set env "deploy/$S" -n $NS OTEL_EXPORTER_OTLP_ENDPOINT=http://collector-equivocado:4317; kubectl rollout status "deploy/$S" -n $NS --timeout=180s | tail -1;;
  ver) titulo "Réplicas del Collector (1: el Collector está bien)"; prom 'sum by (deployment) (kube_deployment_status_replicas_available{deployment="otel-collector"})'
       titulo "Errores de exportación (solo el servicio afectado)"
       for s in $SERVICIOS; do loki "{app=\"$s\"} |~ \"error de OpenTelemetry|Failed to export\"" 1m 1; done
       titulo "Endpoint efectivo"
       for s in $SERVICIOS; do E="$(kubectl get deploy "$s" -n $NS -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="OTEL_EXPORTER_OTLP_ENDPOINT")].value}')"
         echo "  $s: ${E:-$(kubectl get cm "$s-config" -n $NS -o jsonpath='{.data.OTEL_EXPORTER_OTLP_ENDPOINT}')}"; done
       echo "Grafana > Jaeger: las trazas nuevas salen sin los spans de ese servicio.";;
  corregir) restaurar_servicio "$S";;
  *) uso "romper|ver|corregir [ordenes|inventario|pagos]";;
esac
