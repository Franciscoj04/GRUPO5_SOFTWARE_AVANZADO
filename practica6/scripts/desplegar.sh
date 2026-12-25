#!/usr/bin/env bash
# Uso (Git Bash, desde practica6): ./scripts/desplegar.sh
set -euo pipefail
cd "$(dirname "$0")/.."
CLUSTER="${CLUSTER:-ticketera-cluster}"

for c in docker kubectl kind helm; do command -v "$c" >/dev/null || { echo "Falta $c"; exit 1; }; done
kubectl config use-context "kind-$CLUSTER"
kubectl get kafka ticketera-kafka -n ticketera >/dev/null || { echo "Primero ejecuta ./scripts/levantar_base.sh"; exit 1; }
if [ "$(kubectl get deploy consumidor -n ticketera -o jsonpath='{.spec.replicas}' 2>/dev/null || true)" -gt 0 ] 2>/dev/null; then
  echo "El consumidor de la Práctica 3 está activo: comparte el grupo 'pagos' y partiría la traza. Apágalo con:"
  echo "  kubectl scale deploy/consumidor deploy/productor -n ticketera --replicas=0"
  exit 1
fi

kubectl create namespace monitoring --dry-run=client -o yaml | kubectl apply -f -
# El webhook se toma de DISCORD_WEBHOOK_URL o se pide por teclado. Vacío: se despliega sin notificaciones.
URL="${DISCORD_WEBHOOK_URL:-}"
if [ -z "$URL" ] && ! kubectl get secret alertmanager-discord -n monitoring >/dev/null 2>&1; then
  read -rsp "Pega la URL del webhook de Discord (Enter para omitir): " URL || true; echo
  if [ -z "$URL" ]; then
    echo "AVISO: sin webhook las alertas no llegarán a Discord. Repite con DISCORD_WEBHOOK_URL=... para configurarlo."
    URL="http://127.0.0.1:9/sin-configurar"
  fi
fi
if [ -n "$URL" ]; then
  kubectl create secret generic alertmanager-discord -n monitoring --from-literal=webhook-url="$URL" \
    --dry-run=client -o yaml | kubectl apply -f -
fi

# Helm 4 aplica del lado del servidor y rechaza reparar lo que se cambió con kubectl si no se fuerza. Helm 3 no tiene la opción.
FORZAR=""; if helm upgrade --help 2>/dev/null | grep -e --force-conflicts >/dev/null; then FORZAR="--server-side=true --force-conflicts"; fi
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts --force-update
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack --version 96.9.1 \
  -n monitoring -f helm/kube-prometheus-stack-values.yaml --wait --timeout 15m $FORZAR

kubectl create namespace observability --dry-run=client -o yaml | kubectl apply -f -
helm repo add jaegertracing https://jaegertracing.github.io/helm-charts --force-update
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts --force-update
helm repo add grafana-community https://grafana-community.github.io/helm-charts --force-update
helm repo add grafana https://grafana.github.io/helm-charts --force-update
helm repo update prometheus-community jaegertracing open-telemetry grafana-community grafana
# Charts e imágenes son independientes entre sí: van en paralelo y se falla si alguno falla.
esperar(){ local r=0 p; for p in "$@"; do wait "$p" || r=1; done; [ $r -eq 0 ] || { echo "Falló un paso en paralelo (ver arriba)"; exit 1; }; }
instalar(){ helm upgrade --install "$1" "$2" --version "$3" -n observability -f "helm/$4" --wait --timeout 10m $FORZAR >/dev/null && echo "$1 listo"; }
PIDS=()
instalar jaeger jaegertracing/jaeger 4.2.0 jaeger-values.yaml & PIDS+=($!)
instalar otel-collector open-telemetry/opentelemetry-collector 0.182.0 otel-collector-values.yaml & PIDS+=($!)
instalar loki grafana-community/loki 22.6.1 loki-values.yaml & PIDS+=($!)
instalar alloy grafana/alloy 1.17.0 alloy-values.yaml & PIDS+=($!)
for s in ordenes inventario pagos; do
  docker build -q -f "$s/Dockerfile" -t "ticketera-$s:p6" . & PIDS+=($!)
done
esperar "${PIDS[@]}"
kind load docker-image ticketera-ordenes:p6 ticketera-inventario:p6 ticketera-pagos:p6 --name "$CLUSTER"

kubectl apply -f k8s/kafka-exporter.yaml
kubectl apply -f k8s/inventario.yaml -f k8s/ordenes.yaml -f k8s/pagos.yaml
kubectl apply -f k8s/servicemonitors.yaml -f k8s/prometheusrule.yaml
kubectl apply -f k8s/datasource-jaeger.yaml -f k8s/datasource-loki.yaml
kubectl apply -f dashboards/negocio-configmap.yaml -f dashboards/servicios-configmap.yaml \
  -f dashboards/kubernetes-configmap.yaml
kubectl rollout restart deploy/inventario deploy/ordenes deploy/pagos -n ticketera
kubectl rollout status deploy/inventario -n ticketera --timeout=240s
kubectl rollout status deploy/ordenes -n ticketera --timeout=240s
kubectl rollout status deploy/pagos -n ticketera --timeout=240s
echo "Listo. Ahora: ./scripts/verificar_integrante1.sh y ./scripts/verificar_integrante3.sh; el diagnóstico guiado está en docs/integrante2_trazas_diagnostico.md"
