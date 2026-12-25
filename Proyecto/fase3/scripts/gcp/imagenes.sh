#!/usr/bin/env bash
# Construye y publica las 5 imágenes en Artifact Registry desde este equipo (primer despliegue o emergencia).
# El camino normal es Jenkins. Uso: REGISTRY=REGION-docker.pkg.dev/PROYECTO/ticketera TAG=v3.0.0 ./imagenes.sh [nombre...]
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
REGISTRY="${REGISTRY:?define REGISTRY}"; TAG="${TAG:?define TAG}"
gcloud auth print-access-token | docker login -u oauth2accesstoken --password-stdin "https://${REGISTRY%%/*}"
publicar() {
  local ctx="$ROOT/$2" file="$ROOT/$3"
  docker build -q -t "$REGISTRY/ticketera-$1:$TAG" -f "$file" "$ctx" && docker push -q "$REGISTRY/ticketera-$1:$TAG"
}
[ $# -gt 0 ] || set -- monolito inventory payments web detector
for n in "$@"; do
  case $n in
    monolito)  publicar monolito  monolito monolito/Dockerfile ;;
    inventory) publicar inventory services/inventory services/inventory/Dockerfile ;;
    payments)  publicar payments  services/payments services/payments/Dockerfile ;;
    web)       publicar web       . web/Dockerfile ;;
    detector)  publicar detector  services/anomaly-detector services/anomaly-detector/Dockerfile ;;
    *) echo "imagen desconocida: $n" >&2; exit 1 ;;
  esac
done
