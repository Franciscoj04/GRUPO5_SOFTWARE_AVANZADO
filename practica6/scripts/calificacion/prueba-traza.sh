#!/usr/bin/env bash
# Hace una compra y da los enlaces para mostrarla en Grafana como una sola traza (gRPC + Kafka).
# Uso: prueba-traza.sh [normal|rechazada]. Requiere accesos.sh.
. "$(dirname "$0")/lib.sh"
case "${1:-normal}" in normal) A=DEMO;; rechazada) A=FAIL;; *) uso "[normal|rechazada]";; esac
T="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
titulo "Compra ${1:-normal}"
curl -s -m 15 -XPOST localhost:8081/api/compras -H "traceparent: 00-$T-00f067aa0ba902b7-01" \
  -d "{\"asiento\":\"$A-$T\",\"monto\":100,\"moneda\":\"GTQ\"}" || { echo "Primero ejecuta accesos.sh"; exit 1; }
echo; echo "trace_id: $T"; echo "Esperando a que el Collector envíe el lote..."
for _ in $(seq 20); do
  J="$(kubectl get --raw "/api/v1/namespaces/$OBS/services/jaeger:16686/proxy/api/traces/$T" 2>/dev/null)"
  grep -q '"publish \(pagos.procesados\|ordenes.dlq\)"' <<<"$J" && break; sleep 2
done
titulo "Traza"
echo "  servicios: $(grep -oE '"serviceName":"[a-z]+"' <<<"$J" | cut -d'"' -f4 | sort -u | paste -sd' ')"
echo "  spans:     $(grep -oE '"operationName"' <<<"$J" | wc -l)"
titulo "Logs con el mismo trace_id"; loki "{namespace=\"ticketera\"} |= \"$T\"" 5m 20
exp(){ echo "  http://localhost:3000/explore?schemaVersion=1&orgId=1&panes=$(urlenc "{\"a\":{\"datasource\":\"$1\",\"queries\":[{\"refId\":\"A\",\"datasource\":{\"type\":\"$1\",\"uid\":\"$1\"},$2}],\"range\":{\"from\":\"now-1h\",\"to\":\"now\"}}}")"; }
titulo "Abrir en Grafana"
echo "Traza (botón 'Related logs' para ir a los logs):"; exp jaeger "\"query\":\"$T\""
echo "Logs (clic en una línea y luego 'Ver traza'):"; exp loki "\"expr\":\"{namespace=\\\"ticketera\\\"} |= \\\"$T\\\"\""
