#!/usr/bin/env bash
# Instala en el clúster de GCP todo lo que no son las aplicaciones. Requiere el túnel (tunel.sh) y KUBECONFIG.
#   PUBLIC_HOST=34-41-161-200.sslip.io ./scripts/gcp/desplegar-base.sh
set -euo pipefail
: "${PUBLIC_HOST:?define PUBLIC_HOST}"; export PUBLIC_HOST
[ "$(kubectl config view --minify -o jsonpath='{.clusters[0].name}')" = ticketera ] || { echo "KUBECONFIG no apunta al clúster de GCP" >&2; exit 1; }
export DEMO_PASSWORD="${DEMO_PASSWORD:-$(openssl rand -hex 5)}"   # solo se usa si el Secret aún no existe
cd "$(dirname "$0")/../k8s"
for s in 01-base 02b-edge-controllers 03-edge-config 04-secrets 02-strimzi 05-datos 06-plataforma 07-registrar-esquemas; do
  echo "=== $s ($(date +%T))"; "./$s.sh"
done
echo "Contraseña de los usuarios demo: kubectl -n plataforma get secret keycloak-admin -o jsonpath='{.data.DEMO_PASSWORD}' | base64 -d"
