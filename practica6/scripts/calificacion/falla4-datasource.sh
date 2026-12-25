#!/usr/bin/env bash
# Falla 4: quita una fuente de datos de Grafana. Uso: falla4-datasource.sh romper|ver|corregir [loki|jaeger|prometheus]
# Reinicia Grafana al romper: sin reinicio, la fuente borrada sigue apareciendo. Hay que volver a iniciar sesión.
. "$(dirname "$0")/lib.sh"; D="${2:-loki}"
case "$D" in loki|jaeger) CM="datasource-$D";; prometheus) CM=monitoring-kube-prometheus-grafana-datasource;; *) uso "romper|ver|corregir [loki|jaeger|prometheus]";; esac
case "${1:-}" in
  romper) kubectl delete cm "$CM" -n $MON; kubectl rollout restart deploy/monitoring-grafana -n $MON; kubectl rollout status deploy/monitoring-grafana -n $MON --timeout=180s | tail -1;;
  ver) titulo "Fuentes en Grafana (deben estar loki, jaeger y prometheus)"
       P="$(kubectl get secret monitoring-grafana -n $MON -o jsonpath='{.data.admin-password}' | base64 -d)"
       curl -s -m 10 --retry 8 --retry-all-errors --retry-delay 2 -u "admin:$P" localhost:3000/api/datasources | grep -oE '"uid":"[a-z]+"' | cut -d'"' -f4 | sort -u | sed 's/^/  /' || echo "  Primero ejecuta accesos.sh"
       echo "Grafana > Connections > Data sources. Los paneles o enlaces que la usan dan error.";;
  corregir) if [ "$D" = prometheus ]; then helm_monitoring; else kubectl apply -f "k8s/$CM.yaml"; fi; echo "Grafana la recarga en segundos.";;
  *) uso "romper|ver|corregir [loki|jaeger|prometheus]";;
esac
