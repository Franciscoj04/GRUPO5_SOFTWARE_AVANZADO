#!/usr/bin/env bash
# Ejecutar en cp (kubectl configurado). Aplica el primer despliegue de la ticketera.
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

"$DIR/scripts/operacion/quitar-taint.sh"
kubectl apply -f "$DIR/manifests/deployment.yaml" -f "$DIR/manifests/service.yaml"
kubectl rollout status deployment/ticketera-web --timeout=120s
kubectl get pods -l app=ticketera-web -o wide
kubectl get svc ticketera-web
