#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHART_DIR="$ROOT_DIR/helm/ticketera"

helm lint "$CHART_DIR" -f "$CHART_DIR/values-staging.yaml"
helm lint "$CHART_DIR" -f "$CHART_DIR/values-produccion.yaml"
helm template ticketera "$CHART_DIR" --namespace staging -f "$CHART_DIR/values-staging.yaml" >/dev/null
helm template ticketera "$CHART_DIR" --namespace produccion -f "$CHART_DIR/values-produccion.yaml" >/dev/null

echo "Chart válido para staging y produccion."
