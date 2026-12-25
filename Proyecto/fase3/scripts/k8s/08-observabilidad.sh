#!/usr/bin/env bash
# Prometheus, Alertmanager, Grafana, Loki, Alloy, Jaeger y el Collector de OpenTelemetry.
# GRAFANA_PASSWORD y DISCORD_WEBHOOK_URL solo hacen falta la primera vez; quedan en Secrets, nunca en Git.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"; O="$ROOT/k8s/observabilidad"; NS=observabilidad
KC="$(kubectl -n plataforma get configmap keycloak-public-config -o jsonpath='{.data.KC_HOSTNAME}')"
URL="${KC%/auth}"; HOST="${URL#*://}"; GRAFANA="$URL/grafana"

existe() { kubectl -n $NS get secret "$1" >/dev/null 2>&1; }
if [ -n "${DISCORD_WEBHOOK_URL:-}" ]; then
  kubectl apply -f - <<YAML
{"apiVersion":"v1","kind":"Secret","metadata":{"name":"alertmanager-discord","namespace":"$NS"},"stringData":{"webhook-url":"$DISCORD_WEBHOOK_URL"}}
YAML
elif ! existe alertmanager-discord; then echo "Falta DISCORD_WEBHOOK_URL" >&2; exit 1; fi
existe grafana-admin || kubectl -n $NS create secret generic grafana-admin \
  --from-literal=admin-user=admin --from-literal=admin-password="${GRAFANA_PASSWORD:-$(openssl rand -hex 12)}"

instalar() { helm upgrade --install "$1" "$2" --version "$3" -n $NS -f "$O/$4" --wait --timeout 10m "${@:5}" >/dev/null && echo "$1 listo"; }
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts --force-update >/dev/null
helm repo add grafana https://grafana.github.io/helm-charts --force-update >/dev/null
helm repo add grafana-community https://grafana-community.github.io/helm-charts --force-update >/dev/null
helm repo add jaegertracing https://jaegertracing.github.io/helm-charts --force-update >/dev/null
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts --force-update >/dev/null

# Los CRD de Prometheus Operator van primero: los demás recursos los usan.
instalar kube-prometheus-stack prometheus-community/kube-prometheus-stack 96.9.1 prometheus-values.yaml \
  --set grafana.admin.existingSecret=grafana-admin \
  --set-string "grafana.grafana\.ini.server.root_url=$GRAFANA" \
  --set "grafana.grafana\.ini.server.serve_from_sub_path=true"
instalar loki grafana-community/loki 22.6.1 loki-values.yaml
instalar jaeger jaegertracing/jaeger 4.2.0 jaeger-values.yaml
instalar otel-collector open-telemetry/opentelemetry-collector 0.182.0 otel-collector-values.yaml
instalar alloy grafana/alloy 1.17.0 alloy-values.yaml

kubectl apply -f "$O/datasources.yaml" -f "$O/servicemonitors.yaml"
for f in reglas-slo reglas-servicios; do sed "s|__GRAFANA__|$GRAFANA|" "$O/$f.yaml" | kubectl apply -f -; done
"$O/grafana-dashboards-cm.sh"

# Grafana bajo el mismo dominio y certificado del borde (con usuario y contraseña).
kubectl apply -f - <<YAML
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: { name: grafana, namespace: $NS }
spec:
  ingressClassName: traefik
  rules:
    - host: "$HOST"
      http:
        paths:
          - { path: /grafana, pathType: Prefix, backend: { service: { name: kube-prometheus-stack-grafana, port: { number: 80 } } } }
YAML
echo "Grafana: $GRAFANA  (admin / kubectl -n $NS get secret grafana-admin -o jsonpath='{.data.admin-password}' | base64 -d)"
