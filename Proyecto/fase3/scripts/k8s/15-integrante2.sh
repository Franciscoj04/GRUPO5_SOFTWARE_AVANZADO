#!/usr/bin/env bash
# Publica la web, el borde/TLS y el detector después de instalar sus controladores.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
HOST="${PUBLIC_HOST:?define PUBLIC_HOST (por ejemplo 34-12-56-78.sslip.io)}"
EMAIL="${LETSENCRYPT_EMAIL:?define LETSENCRYPT_EMAIL para cert-manager}"
WEB_REPO="${WEB_IMAGE_REPO:?define WEB_IMAGE_REPO sin tag}"
DETECTOR_REPO="${DETECTOR_IMAGE_REPO:?define DETECTOR_IMAGE_REPO sin tag}"
TAG="${TAG:-latest}"
INGRESS_CLASS="${INGRESS_CLASS:-traefik}"
ISSUER="${ISSUER:-letsencrypt-prod}"

kubectl get ingressclass "$INGRESS_CLASS" >/dev/null || {
  echo "No existe la IngressClass $INGRESS_CLASS. Instala el controlador de Ingress primero." >&2
  exit 1
}
kubectl -n cert-manager rollout status deployment/cert-manager --timeout=180s
kubectl -n cert-manager rollout status deployment/cert-manager-webhook --timeout=180s
kubectl -n traefik rollout status daemonset/traefik --timeout=180s

EXPECTED_URL="https://${HOST}"
APP_URL="$(kubectl -n plataforma get configmap keycloak-public-config -o jsonpath='{.data.APP_URL}')"
if [ "$APP_URL" != "$EXPECTED_URL" ]; then
  echo "Keycloak se importó para ${APP_URL:-sin APP_URL}, pero el borde apunta a $EXPECTED_URL." >&2
  echo "Ejecuta 03-edge-config.sh con PUBLIC_HOST=$HOST antes de iniciar Keycloak por primera vez." >&2
  exit 1
fi

helm upgrade --install borde "$ROOT/helm/borde" -n plataforma \
  --set-string host="$HOST" \
  --set-string email="$EMAIL" \
  --set-string ingressClass="$INGRESS_CLASS" \
  --set-string issuer="$ISSUER" \
  --set-string web.image="$WEB_REPO" \
  --set-string web.tag="$TAG" \
  --atomic --wait --timeout 8m

helm upgrade --install detector "$ROOT/helm/detector" -n aplicacion \
  --set-string image="$DETECTOR_REPO" \
  --set-string tag="$TAG" \
  --atomic --wait --timeout 8m

kubectl -n plataforma get ingress,certificate,deploy/web
kubectl -n aplicacion get deploy/detector,deploy/mlflow,svc/mlflow
