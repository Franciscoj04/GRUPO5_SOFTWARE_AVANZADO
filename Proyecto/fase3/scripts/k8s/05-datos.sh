#!/usr/bin/env bash
# PostgreSQL x3 (StatefulSet+PVC), Redis y Keycloak. Realm y servicios parten de los contratos existentes.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
kubectl -n plataforma get configmap keycloak-public-config >/dev/null 2>&1 || {
  echo "Falta keycloak-public-config. Ejecuta scripts/k8s/03-edge-config.sh antes de instalar Keycloak." >&2
  exit 1
}
kubectl -n datos create configmap postgres-monolito-init \
  --from-file=10-init.sql="$ROOT/monolito/infra/postgres/init.sql" \
  --from-file=20-aplicacion.sql="$ROOT/monolito/infra/postgres/20-aplicacion.sql" --dry-run=client -o yaml | kubectl apply -f -
kubectl -n plataforma create configmap keycloak-realm \
  --from-file=realm-ticketera.json="$ROOT/identity/realm-ticketera.json" --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -f "$ROOT/k8s/datos/"
for s in postgres-monolito postgres-inventory postgres-payments redis; do kubectl -n datos rollout status statefulset/$s --timeout=300s; done
kubectl apply -f "$ROOT/k8s/plataforma/keycloak.yaml"
kubectl -n plataforma rollout status statefulset/keycloak --timeout=420s
kubectl -n datos get pvc
