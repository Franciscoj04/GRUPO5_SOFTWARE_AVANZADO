#!/usr/bin/env bash
# Carga los dashboards JSON de Fase 2 como ConfigMaps (el sidecar de Grafana los importa solo).
set -euo pipefail
cd "$(dirname "$0")/../../observability/grafana"
for f in dashboard-tecnico dashboard-negocio; do
  kubectl -n observabilidad create configmap "grafana-$f" --from-file="$f.json" --dry-run=client -o yaml \
    | kubectl label --local -f - grafana_dashboard=1 -o yaml | kubectl apply -f -
done
