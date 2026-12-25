#!/usr/bin/env bash
# Funciones comunes de los scripts de calificación. Solo necesita kubectl, helm, curl y k6.
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."      # siempre se trabaja desde practica6/
CTX="kind-${CLUSTER:-ticketera-cluster}"
NS=ticketera
MON=monitoring
OBS=observability
SERVICIOS="ordenes inventario pagos"
AM_SECRET=alertmanager-monitoring-kube-prometheus-alertmanager

kubectl(){ MSYS_NO_PATHCONV=1 command kubectl --context "$CTX" "$@"; }
kubectl get ns "$NS" >/dev/null 2>&1 || { echo "No responde el clúster $CTX. ¿Está Docker encendido? ¿Tiene otro nombre? Usa CLUSTER=nombre"; exit 1; }

titulo(){ printf '\n== %s ==\n' "$*"; }
ok(){ echo "  [OK] $1"; }
bad(){ echo "  [FALLA] $1"; FALLOS=$((${FALLOS:-0}+1)); }

urlenc(){ local LC_ALL=C s="$1" o="" c i; for ((i=0;i<${#s};i++)); do c="${s:i:1}"
  case "$c" in [a-zA-Z0-9._~-]) o+="$c";; *) printf -v c '%%%02X' "'$c"; o+="$c";; esac; done; echo "$o"; }

# Consulta Prometheus e imprime "etiquetas => valor", una serie por línea.
prom(){
  kubectl get --raw "/api/v1/namespaces/$MON/services/monitoring-kube-prometheus-prometheus:9090/proxy/api/v1/query?query=$(urlenc "$1")" 2>/dev/null \
    | grep -oE '"metric":\{[^}]*\},"value":\[[^]]*\]' \
    | sed -E 's/"metric":\{([^}]*)\},"value":\[[0-9.]+,"([^"]*)"\]/  \1 => \2/; s/"//g'
}
# Consulta Loki e imprime servicio, mensaje, causa y latencia de las últimas líneas.
loki(){
  kubectl get --raw "/api/v1/namespaces/$OBS/services/loki-gateway:80/proxy/loki/api/v1/query_range?since=${2:-3m}&limit=${3:-6}&query=$(urlenc "$1")" 2>/dev/null \
    | sed 's/\\\\\\"/'"'"'/g; s/\\"/"/g' | grep -oE '\{"timestamp"[^}]*\}' | sort \
    | while IFS= read -r l; do printf '  '; grep -oE '"(nivel|servicio|mensaje|causa|latencia_ms|trace_id)":("[^"]*"|[0-9]+)' <<<"$l" | cut -c1-170 | paste -sd' '; done
}
hay_trafico(){ prom 'sum(rate(ticketera_requests_total{service="ordenes"}[1m])) > 0' | grep -q '=>' || echo "AVISO: no hay tráfico. Ejecuta trafico.sh en otra terminal; sin él no se ven síntomas ni alertas."; }

# Helm 4 aplica del lado del servidor y rechaza reparar lo que se cambió con kubectl si no se fuerza. Helm 3 no tiene la opción.
FORZAR=""; if helm upgrade --help 2>/dev/null | grep -e --force-conflicts >/dev/null; then FORZAR="--server-side=true --force-conflicts"; fi
helm_monitoring(){
  helm repo add prometheus-community https://prometheus-community.github.io/helm-charts >/dev/null 2>&1
  helm --kube-context "$CTX" upgrade monitoring prometheus-community/kube-prometheus-stack --version 96.9.1 \
    -n "$MON" -f helm/kube-prometheus-stack-values.yaml --wait --timeout 5m $FORZAR | grep STATUS
}
ruta_actual(){ kubectl get secret "$AM_SECRET" -n "$MON" -o jsonpath='{.data.alertmanager\.yaml}' | base64 -d; }

# Configuración que Alertmanager tiene cargada en este momento (el Secret tarda hasta 2 min en llegar).
ruta_cargada(){ kubectl get --raw "/api/v1/namespaces/$MON/services/monitoring-kube-prometheus-alertmanager:9093/proxy/api/v2/status" 2>/dev/null | grep -q 'receiver: discord' && echo discord || echo null; }
esperar_ruta(){ local i; echo "Esperando a que Alertmanager cargue el cambio (hasta 2 min)..."
  for i in $(seq 30); do [ "$(ruta_cargada)" = "$1" ] && { echo "Cargado."; return; }; sleep 5; done; echo "AVISO: aún no lo carga; espera un poco más."; }
# Espera a que Prometheus vea (1) o deje de ver (0) el target de un servicio.
esperar_target(){ local i n; echo "Esperando a Prometheus (hasta 2 min)..."
  for i in $(seq 30); do n="$(prom "count(up{job=\"$1\"} == 1)" | grep -c '=>')"; [ "$n" = "$2" ] && { echo "Listo."; return; }; sleep 5; done; echo "AVISO: aún no cambia; espera un poco más."; }

# Quita variables puestas con "set env" y vuelve a aplicar el manifiesto; reinicia solo si cambió el ConfigMap.
restaurar_servicio(){
  local s="$1" out
  kubectl set env "deploy/$s" -n "$NS" FAULT_ENABLED- FAULT_LATENCY_MS- FAULT_ERROR_RATE- OTEL_EXPORTER_OTLP_ENDPOINT- >/dev/null
  out="$(kubectl apply -f "k8s/$s.yaml")"
  if grep -q "configmap/$s-config configured" <<<"$out"; then kubectl rollout restart "deploy/$s" -n "$NS" >/dev/null; fi
  kubectl rollout status "deploy/$s" -n "$NS" --timeout=180s | tail -1
}
uso(){ echo "Uso: $0 $1"; exit 1; }
