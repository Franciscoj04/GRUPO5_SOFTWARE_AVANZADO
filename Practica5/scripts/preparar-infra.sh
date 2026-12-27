#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

kubectl apply -f "$ROOT_DIR/infra/namespaces.yaml"
kubectl apply -f "$ROOT_DIR/infra/rbac.yaml"

helm repo add jenkins https://charts.jenkins.io >/dev/null 2>&1 || true
helm repo update jenkins
helm upgrade --install jenkins jenkins/jenkins \
  --version 5.15.26 \
  --namespace jenkins \
  --values "$ROOT_DIR/jenkins/values.yaml" \
  --wait \
  --timeout 10m

"$ROOT_DIR/scripts/validar-helm.sh"
