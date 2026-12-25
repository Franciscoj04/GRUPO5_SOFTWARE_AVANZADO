#!/usr/bin/env bash
# Fija el origen público antes de importar el realm de Keycloak.
# Producción: PUBLIC_HOST=34-12-56-78.sslip.io. Sin PUBLIC_HOST usa los puertos locales.
set -euo pipefail

if [ -n "${PUBLIC_HOST:-}" ]; then
  APP_URL="${APP_URL:-https://${PUBLIC_HOST}}"
  KC_HOSTNAME="${KC_HOSTNAME:-https://${PUBLIC_HOST}/auth}"
else
  APP_URL="${APP_URL:-http://localhost:5173}"
  KC_HOSTNAME="${KC_HOSTNAME:-http://localhost:8080/auth}"
fi

kubectl -n plataforma create configmap keycloak-public-config \
  --from-literal=APP_URL="$APP_URL" \
  --from-literal=KC_HOSTNAME="$KC_HOSTNAME" \
  --from-literal=TEST_CLIENT_ENABLED=false \
  --dry-run=client -o yaml | kubectl apply -f -

echo "Configuración pública de Keycloak preparada para $APP_URL"
