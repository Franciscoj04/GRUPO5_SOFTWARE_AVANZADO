#!/usr/bin/env bash
# Crea los Secrets con valores aleatorios. NADA se guarda en git. Re-ejecutar NO rota si ya existen
# (usa --dry-run | apply solo si falta), para no desincronizar BD y aplicaciones.
set -euo pipefail
rnd() { openssl rand -hex 16; }
exists() { kubectl -n "$1" get secret "$2" >/dev/null 2>&1; }

if ! exists datos postgres-monolito; then
  PM=$(rnd); PI=$(rnd); PP=$(rnd); TOK=$(rnd); QR=$(rnd); KC=$(rnd)
  kubectl -n datos create secret generic postgres-monolito  --from-literal=POSTGRES_USER=ticketera --from-literal=POSTGRES_PASSWORD="$PM" --from-literal=POSTGRES_DB=ticketera_db
  kubectl -n datos create secret generic postgres-inventory --from-literal=POSTGRES_USER=inventory --from-literal=POSTGRES_PASSWORD="$PI" --from-literal=POSTGRES_DB=inventory_db
  kubectl -n datos create secret generic postgres-payments  --from-literal=POSTGRES_USER=payments  --from-literal=POSTGRES_PASSWORD="$PP" --from-literal=POSTGRES_DB=payments_db
  kubectl -n plataforma create secret generic keycloak-admin --from-literal=KEYCLOAK_ADMIN=admin --from-literal=KEYCLOAK_ADMIN_PASSWORD="$KC" --from-literal=DEMO_PASSWORD="${DEMO_PASSWORD:?defina DEMO_PASSWORD antes de ejecutar}"
  kubectl -n aplicacion create secret generic monolito-secrets  --from-literal=POSTGRES_PASSWORD="$PM" --from-literal=INVENTORY_INTERNAL_TOKEN="$TOK" --from-literal=QR_SIGNING_SECRET="$QR"
  kubectl -n aplicacion create secret generic inventory-secrets --from-literal=POSTGRES_PASSWORD="$PI" --from-literal=INVENTORY_INTERNAL_TOKEN="$TOK" --from-literal=QR_SIGNING_SECRET="$QR"
  kubectl -n aplicacion create secret generic payments-secrets  --from-literal=DB_PASSWORD="$PP"
  echo "Secrets creados."
else
  echo "Secrets ya existen; no se rotan."
fi
exists plataforma jenkins-admin || kubectl -n plataforma create secret generic jenkins-admin --from-literal=user=admin --from-literal=password="$(rnd)"
