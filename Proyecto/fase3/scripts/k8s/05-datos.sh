#!/usr/bin/env bash
# PostgreSQL x3 (StatefulSet+PVC), Redis y Keycloak. Init SQL y realm salen de los archivos de Fase 1 (no se duplican).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
kubectl -n datos create configmap postgres-monolito-init \
  --from-file=10-init.sql="$ROOT/monolito/infra/postgres/init.sql" \
  --from-file=20-aplicacion.sql="$ROOT/monolito/infra/postgres/20-aplicacion.sql" --dry-run=client -o yaml | kubectl apply -f -
kubectl -n plataforma create configmap keycloak-realm \
  --from-file=realm-ticketera.json="$ROOT/monolito/infra/keycloak/realm-ticketera.json" --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -f "$ROOT/k8s/datos/"
for s in postgres-monolito postgres-inventory postgres-payments redis; do kubectl -n datos rollout status statefulset/$s --timeout=300s; done
kubectl apply -f "$ROOT/k8s/plataforma/keycloak.yaml"
kubectl -n plataforma rollout status statefulset/keycloak --timeout=420s
kubectl -n datos get pvc
