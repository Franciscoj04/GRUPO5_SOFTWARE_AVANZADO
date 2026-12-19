#!/usr/bin/env bash
# Despliegue manual de las 3 aplicaciones (el pipeline Jenkins hace lo mismo con tag = SHA).
# Uso: TAG=abc1234 REGISTRY=docker.io/franciscoj04 ./09-apps.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
REGISTRY="${REGISTRY:-docker.io/franciscoj04}"; TAG="${TAG:-latest}"
# Inventory y Payments primero: el monolito depende de Inventory por gRPC
for pair in inventory:ticketera-inventory payments:ticketera-payments monolito:ticketera-monolito; do
  rel=${pair%%:*}; img=${pair##*:}
  helm upgrade --install "$rel" "$ROOT/helm/$rel" -n aplicacion \
    --set image.repository="$REGISTRY/$img" --set image.tag="$TAG" --atomic --wait --timeout 6m
done
helm list -A
kubectl -n aplicacion get deploy,hpa,pdb,pods -o wide
