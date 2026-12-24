#!/usr/bin/env bash
# Uso (Git Bash, desde practica6): ./scripts/desplegar.sh
set -euo pipefail
cd "$(dirname "$0")/.."
CLUSTER="${CLUSTER:-ticketera-cluster}"

for c in docker kubectl kind helm; do command -v "$c" >/dev/null || { echo "Falta $c"; exit 1; }; done
kubectl config use-context "kind-$CLUSTER"
kubectl get kafka ticketera-kafka -n ticketera >/dev/null || { echo "Primero levanta Practica 3 (install.sh)"; exit 1; }

kubectl create namespace monitoring --dry-run=client -o yaml | kubectl apply -f -
if ! kubectl get secret alertmanager-discord -n monitoring >/dev/null 2>&1; then
  read -rsp "Pega la URL del webhook de Discord y presiona Enter: " URL; echo
  [ -n "$URL" ] || { echo "URL vacía"; exit 1; }
  kubectl create secret generic alertmanager-discord -n monitoring --from-literal=webhook-url="$URL"
fi

helm repo add prometheus-community https://prometheus-community.github.io/helm-charts --force-update
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack --version 96.9.1 \
  -n monitoring -f helm/kube-prometheus-stack-values.yaml --wait --timeout 15m

kubectl create namespace observability --dry-run=client -o yaml | kubectl apply -f -
helm repo add jaegertracing https://jaegertracing.github.io/helm-charts --force-update
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts --force-update
helm repo add grafana-community https://grafana-community.github.io/helm-charts --force-update
helm repo add grafana https://grafana.github.io/helm-charts --force-update
helm repo update prometheus-community jaegertracing open-telemetry grafana-community grafana
helm upgrade --install jaeger jaegertracing/jaeger --version 4.2.0 \
  -n observability -f helm/jaeger-values.yaml --wait --timeout 10m
helm upgrade --install otel-collector open-telemetry/opentelemetry-collector --version 0.182.0 \
  -n observability -f helm/otel-collector-values.yaml --wait --timeout 10m
helm upgrade --install loki grafana-community/loki --version 22.6.1 \
  -n observability -f helm/loki-values.yaml --wait --timeout 10m
helm upgrade --install alloy grafana/alloy --version 1.17.0 \
  -n observability -f helm/alloy-values.yaml --wait --timeout 10m

docker build -f ordenes/Dockerfile -t ticketera-ordenes:p6 .
docker build -f inventario/Dockerfile -t ticketera-inventario:p6 .
docker build -f pagos/Dockerfile -t ticketera-pagos:p6 .
kind load docker-image ticketera-ordenes:p6 --name "$CLUSTER"
kind load docker-image ticketera-inventario:p6 --name "$CLUSTER"
kind load docker-image ticketera-pagos:p6 --name "$CLUSTER"

kubectl apply -f k8s/kafka-exporter.yaml
kubectl apply -f k8s/inventario.yaml -f k8s/ordenes.yaml -f k8s/pagos.yaml
kubectl apply -f k8s/servicemonitors.yaml -f k8s/prometheusrule.yaml
kubectl apply -f k8s/datasource-jaeger.yaml -f k8s/datasource-loki.yaml
kubectl apply -f dashboards/negocio-configmap.yaml -f dashboards/servicios-configmap.yaml
kubectl rollout restart deploy/inventario deploy/ordenes deploy/pagos -n ticketera
kubectl rollout status deploy/inventario -n ticketera --timeout=240s
kubectl rollout status deploy/ordenes -n ticketera --timeout=240s
kubectl rollout status deploy/pagos -n ticketera --timeout=240s
echo "Listo. Ahora: ./scripts/verificar_integrante1.sh; el diagnóstico guiado está en docs/integrante2_trazas_diagnostico.md"
