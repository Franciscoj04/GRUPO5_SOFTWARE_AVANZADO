#!/usr/bin/env bash
# Comprueba la integración completa a través de Grafana (tarda menos de 1 minuto).
# Requiere kubectl y curl. Uso: ./scripts/verificar_integrante3.sh
set -uo pipefail
FAIL=0
ok(){ echo "  [OK] $1"; }
bad(){ echo "  [FALLA] $1"; FAIL=1; }
check(){ if [ -n "$2" ] && grep -qE "$3" <<<"$2"; then ok "$1"; else bad "$1"; fi; }

PASS="$(kubectl get secret monitoring-grafana -n monitoring -o jsonpath='{.data.admin-password}' | base64 -d)"
kubectl port-forward -n ticketera svc/ordenes 18081:8081 >/dev/null 2>&1 & A=$!
kubectl port-forward -n monitoring svc/monitoring-grafana 13000:80 >/dev/null 2>&1 & B=$!
trap 'kill $A $B 2>/dev/null' EXIT
g(){ curl -s -m 20 -u "admin:$PASS" "http://localhost:13000$1" "${@:2}"; }
prom(){ g /api/datasources/proxy/uid/prometheus/api/v1/query -G --data-urlencode "query=$1"; }
loki(){ g /api/datasources/proxy/uid/loki/loki/api/v1/query_range -G --data-urlencode "query=$1" --data-urlencode since=15m; }
for _ in $(seq 20); do g /api/health | grep -q ok && curl -fs localhost:18081/readyz && break; sleep 1; done

echo "1. Grafana: fuentes de datos y dashboards como código"
DS="$(g /api/datasources)"
for u in prometheus loki jaeger; do check "datasource $u" "$DS" "\"uid\":\"$u\""; done
check "derived field log -> traza" "$DS" '"derivedFields":\[.*"datasourceUid":"jaeger"'
check "enlace traza -> logs" "$DS" '"tracesToLogsV2":\{.*"datasourceUid":"loki".*__trace.traceId'
for u in p6-negocio p6-servicios-red p6-kubernetes; do check "dashboard $u provisionado" "$(g /api/dashboards/uid/$u)" '"provisioned":true'; done

echo "2. Una compra normal y una con pago rechazado"
T1="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"; T2="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
compra(){ curl -s -o /dev/null -w '%{http_code}' -XPOST localhost:18081/api/compras -H "traceparent: 00-$1-00f067aa0ba902b7-01" \
  -d "{\"asiento\":\"$2-$1\",\"monto\":100,\"moneda\":\"GTQ\"}"; }
check "compra normal devuelve 201" "$(compra "$T1" V)" '^201$'
check "compra con pago rechazado devuelve 201 (Pagos es asíncrono)" "$(compra "$T2" FAIL)" '^201$'
echo "  trace_id normal:    $T1"; echo "  trace_id rechazado: $T2"
J=""; L=""; J2=""; L2=""
for _ in $(seq 20); do
  J="$(g /api/datasources/proxy/uid/jaeger/api/traces/$T1)"; J2="$(g /api/datasources/proxy/uid/jaeger/api/traces/$T2)"
  L="$(loki "{namespace=\"ticketera\"} |= \"$T1\"")"; L2="$(loki "{app=\"pagos\", level=\"ERROR\"} |= \"$T2\"")"
  grep -q 'publish pagos.procesados' <<<"$J" && grep -q 'publish ordenes.dlq' <<<"$J2" && grep -q '"app":"pagos"' <<<"$L" && grep -q DLQ <<<"$L2" && break
  sleep 2
done

echo "3. Una sola traza (gRPC + Kafka)"
for s in ordenes inventario pagos; do check "la traza contiene $s" "$J" "\"serviceName\":\"$s\""; done
for o in orden.crear inventario.reservar_asiento "publish ordenes.creadas" pagos.consume.ordenes_creadas pagos.cobrar; do
  check "span: $o" "$J" "\"operationName\":\"$o\""; done
check "el rechazo queda como error en el span de Pagos" "$J2" 'pago REJECTED'

echo "4. Logs en Loki"
for s in ordenes inventario pagos; do check "log de $s con el mismo trace_id" "$L" "\"app\":\"$s\""; done
check "el log de Pagos explica el rechazo" "$L2" 'DLQ'
LB="$(g /api/datasources/proxy/uid/loki/loki/api/v1/labels -G --data-urlencode since=5m)"
check "etiquetas limitadas a app, level y namespace" "$LB" '"data":\["app","level","namespace"\]'

echo "5. Métricas en Prometheus"
for s in ordenes inventario pagos; do check "target $s UP" "$(prom "up{job=\"$s\"} == 1")" '"value"'; done
# El exporter publica el lag después del primer offset confirmado; se espera hasta 40 s.
for _ in $(seq 20); do LAG="$(prom 'kafka_consumergroup_lag{consumergroup="pagos"}')"; grep -q '"value"' <<<"$LAG" && break; sleep 2; done
check "lag del grupo pagos" "$LAG" '"value"'
check "pagos rechazados" "$(prom 'ticketera_pagos_rechazados_total')" '"value"'
check "CPU y memoria de contenedores" "$(prom 'container_memory_working_set_bytes{namespace="ticketera",container="pagos"}')" '"value"'
M="$(prom '{__name__=~"ticketera_.*"}')"
if grep -qiE '"(user_?id|orden_?id|order_?id|asiento|trace_id)":' <<<"$M"; then bad "hay ids en etiquetas"; else ok "sin ids en etiquetas"; fi

[ $FAIL -eq 0 ] && echo "TODO OK" || echo "HAY FALLAS"
exit $FAIL
