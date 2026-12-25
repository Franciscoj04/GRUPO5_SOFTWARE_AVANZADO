#!/usr/bin/env bash
# Primer despliegue de las aplicaciones en GCP (después de desplegar-base.sh y 08-observabilidad.sh).
# Las siguientes versiones las despliega Jenkins.
#   REGISTRY=REGION-docker.pkg.dev/PROYECTO/ticketera TAG=v3.0.0 PUBLIC_HOST=... ./scripts/gcp/desplegar-apps.sh
set -euo pipefail
: "${REGISTRY:?define REGISTRY}" "${TAG:?define TAG}" "${PUBLIC_HOST:?define PUBLIC_HOST}"
export REGISTRY TAG PUBLIC_HOST WEB_IMAGE_REPO="$REGISTRY/ticketera-web" DETECTOR_IMAGE_REPO="$REGISTRY/ticketera-detector"
cd "$(dirname "$0")/../k8s"
./09-apps.sh
./12-migrar-datos.sh
./15-integrante2.sh
kubectl -n plataforma wait --for=condition=Ready certificate/ticketera-tls --timeout=180s
echo "En línea: https://$PUBLIC_HOST"
