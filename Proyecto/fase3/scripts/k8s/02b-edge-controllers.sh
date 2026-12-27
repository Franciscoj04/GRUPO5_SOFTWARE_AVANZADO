#!/usr/bin/env bash
# Instala cert-manager y Traefik sin un Google Cloud Load Balancer.
# Traefik publica 80/443 en los nodos para usar la IP estática de una VM.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
CERT_MANAGER_VERSION="${CERT_MANAGER_VERSION:-v1.22.0}"
TRAEFIK_CHART_VERSION="${TRAEFIK_CHART_VERSION:-43.2.0}"

helm upgrade --install cert-manager oci://quay.io/jetstack/charts/cert-manager \
  --version "$CERT_MANAGER_VERSION" \
  --namespace cert-manager --create-namespace \
  --set crds.enabled=true \
  --wait --timeout 10m

helm repo add traefik https://traefik.github.io/charts --force-update >/dev/null
helm repo update traefik >/dev/null
helm upgrade --install traefik traefik/traefik \
  --version "$TRAEFIK_CHART_VERSION" \
  --namespace traefik --create-namespace \
  --values "$ROOT/k8s/borde/traefik-values.yaml" \
  --wait --timeout 10m

kubectl get ingressclass traefik
kubectl -n cert-manager get deployments
kubectl -n traefik get daemonset traefik
