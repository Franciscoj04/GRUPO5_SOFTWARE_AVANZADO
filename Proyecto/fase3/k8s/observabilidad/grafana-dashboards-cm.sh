#!/usr/bin/env bash
# Carga los dashboards JSON como ConfigMaps (el sidecar de Grafana los importa solo).
# Los exportados desde la interfaz traen ${DS_PROMETHEUS}; al aprovisionarlos se usa el uid real.
set -euo pipefail
cd "$(dirname "$0")/../../observability/grafana"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
for f in *.json; do
  n="grafana-${f%.json}"
  sed 's/\${DS_PROMETHEUS}/prometheus/g' "$f" > "$T/$f"
  kubectl -n observabilidad create configmap "$n" --from-file="$T/$f" --dry-run=client -o yaml \
    | kubectl label --local -f - grafana_dashboard=1 -o yaml | kubectl apply -f -
done
