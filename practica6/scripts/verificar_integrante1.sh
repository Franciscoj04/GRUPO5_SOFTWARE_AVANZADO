#!/usr/bin/env bash
set -uo pipefail
FAIL=0
ok(){ echo "  [OK] $1"; }
bad(){ echo "  [FALLA] $1"; FAIL=1; }
check(){ if eval "$2" >/dev/null 2>&1; then ok "$1"; else bad "$1"; fi; }

kubectl port-forward -n ticketera svc/ordenes 18081:8081 >/dev/null 2>&1 & A=$!
kubectl port-forward -n monitoring svc/monitoring-kube-prometheus-prometheus 19090:9090 >/dev/null 2>&1 & B=$!
trap 'kill $A $B 2>/dev/null' EXIT
sleep 4

echo "1. Servicio"
check "/healthz" "curl -fs localhost:18081/healthz"
curl -s -XPOST localhost:18081/api/compras -d "{\"asiento\":\"V-$RANDOM\",\"monto\":100,\"moneda\":\"GTQ\"}"
M="$(curl -s localhost:18081/metrics | grep '^ticketera')"
echo "$M" | grep -v _bucket
check "métricas RED y de negocio" 'echo "$M" | grep -q duration_seconds_bucket && echo "$M" | grep -q ordenes_creadas'
if echo "$M" | grep -qiE 'user_id|order_id|ordenid|asiento='; then bad "hay ids en etiquetas"; else ok "sin ids en etiquetas"; fi

echo "2. Logs JSON"
L="$(kubectl logs -n ticketera deploy/ordenes --tail=5)"; echo "$L"
check "campos nivel/servicio/mensaje/trace_id/span_id" 'for k in nivel servicio mensaje trace_id span_id; do echo "$L" | grep -q "\"$k\"" || exit 1; done'

echo "3. Prometheus (espera 30 s de scrape)"; sleep 30
q(){ curl -s localhost:19090/api/v1/query --data-urlencode "query=$1"; }
kubectl get servicemonitor,podmonitor,prometheusrule -n ticketera
check "target ordenes UP" "q 'up{job=\"ordenes\"} == 1' | grep -q ordenes"
check "lag de Kafka" "q 'kafka_consumergroup_lag{consumergroup=\"pagos\"}' | grep -q consumergroup"
check "reglas cargadas" "curl -s localhost:19090/api/v1/rules | grep -q TasaDeErroresAlta"

echo "4. Dashboard"
check "ConfigMap con label" "kubectl get cm -n monitoring -l grafana_dashboard=1 | grep -q dashboard-negocio"

[ $FAIL -eq 0 ] && echo "TODO OK" || echo "HAY FALLAS"
exit $FAIL
