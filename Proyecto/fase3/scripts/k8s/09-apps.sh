#!/usr/bin/env bash
# Despliegue manual de las 3 aplicaciones (el pipeline Jenkins hace lo mismo con tag = SHA).
# Uso: TAG=abc1234 REGISTRY=us-central1-docker.pkg.dev/PROYECTO/ticketera ./09-apps.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
REGISTRY="${REGISTRY:?define REGISTRY}"; TAG="${TAG:-latest}"
# Keycloak anuncia siempre su URL pública como emisor. Sin este valor, los servicios rechazan
# el descubrimiento OIDC (la URL interna no coincide) y no arrancan.
KC="$(kubectl -n plataforma get configmap keycloak-public-config -o jsonpath='{.data.KC_HOSTNAME}')"
ISSUER="${KC:?ejecuta 03-edge-config.sh primero}/realms/ticketera"
# Inventory y Payments primero: el monolito depende de Inventory por gRPC
for rel in inventory payments monolito; do
  args=(); [ "$rel" = payments ] || args=(--set-string "config.OIDC_ISSUER=$ISSUER")
  helm upgrade --install "$rel" "$ROOT/helm/$rel" -n aplicacion \
    --set image.repository="$REGISTRY/ticketera-$rel" --set-string image.tag="$TAG" "${args[@]}" \
    --atomic --wait --timeout 6m
done
helm list -A
kubectl -n aplicacion get deploy,hpa,pdb,pods -o wide
