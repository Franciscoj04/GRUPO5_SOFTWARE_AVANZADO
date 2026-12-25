#!/usr/bin/env bash
# Regenera dashboards/*-configmap.yaml a partir de los JSON (fuente única). Uso: ./scripts/generar_configmaps.sh
set -euo pipefail
cd "$(dirname "$0")/../dashboards"
for d in negocio servicios kubernetes; do
  {
    printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: dashboard-%s\n  namespace: monitoring\n' "$d"
    printf '  labels:\n    grafana_dashboard: "1"\ndata:\n  %s.json: |\n' "$d"
    sed -e 's/\r$//' -e 's/^\(.\)/    \1/' "$d.json"
  } > "$d-configmap.yaml"
  echo "dashboards/$d-configmap.yaml"
done
