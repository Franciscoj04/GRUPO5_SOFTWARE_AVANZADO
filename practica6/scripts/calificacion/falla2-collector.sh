#!/usr/bin/env bash
# Falla 2: detiene el Collector. Uso: falla2-collector.sh romper|ver|corregir
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
  romper) kubectl scale deploy/otel-collector -n $OBS --replicas=0;;
  ver) titulo "Réplicas del Collector"; prom 'sum by (deployment) (kube_deployment_status_replicas_available{deployment="otel-collector"})'
       titulo "Errores de exportación (salen en los tres servicios)"
       for s in $SERVICIOS; do loki "{app=\"$s\"} |~ \"error de OpenTelemetry|Failed to export\"" 2m 1; done
       echo "Grafana > dashboard Kubernetes: observability/otel-collector en 0. No llegan trazas de ningún servicio.";;
  corregir)
    if kubectl get deploy otel-collector -n $OBS >/dev/null 2>&1; then kubectl scale deploy/otel-collector -n $OBS --replicas=1
    else helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts >/dev/null 2>&1
      helm --kube-context "$CTX" upgrade --install otel-collector open-telemetry/opentelemetry-collector --version 0.182.0 -n $OBS -f helm/otel-collector-values.yaml $FORZAR | grep STATUS; fi
    kubectl rollout status deploy/otel-collector -n $OBS --timeout=120s | tail -1;;
  *) uso "romper|ver|corregir";;
esac
