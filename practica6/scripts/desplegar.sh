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

docker build -f ordenes/Dockerfile -t ticketera-ordenes:p6 .
kind load docker-image ticketera-ordenes:p6 --name "$CLUSTER"

kubectl apply -f k8s/kafka-exporter.yaml
kubectl apply -f k8s/ordenes.yaml -f k8s/servicemonitors.yaml -f k8s/prometheusrule.yaml
kubectl apply -f dashboards/negocio-configmap.yaml
kubectl rollout restart deploy/ordenes -n ticketera
kubectl rollout status deploy/ordenes -n ticketera --timeout=240s
echo "Listo. Ahora: ./scripts/verificar_integrante1.sh"
