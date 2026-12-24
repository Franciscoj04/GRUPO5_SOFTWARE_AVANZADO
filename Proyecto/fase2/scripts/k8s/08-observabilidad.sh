#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts >/dev/null
helm upgrade --install kube-prometheus-stack prometheus-community/kube-prometheus-stack -n observabilidad \
  -f "$ROOT/k8s/observabilidad/prometheus-values.yaml" \
  --set grafana.adminPassword="${GRAFANA_PASSWORD:?exportar GRAFANA_PASSWORD}" --wait --timeout 10m
kubectl apply -f "$ROOT/k8s/observabilidad/servicemonitors.yaml"
"$ROOT/k8s/observabilidad/grafana-dashboards-cm.sh"
