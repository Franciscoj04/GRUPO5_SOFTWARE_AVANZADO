#!/usr/bin/env bash
# PRUEBA DE INICIO A FIN. Correrla antes de la calificación y después de cada caso.   ./verificar.sh [--drift]
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
si() { local t="$1"; shift; "$@" >/dev/null 2>&1 && ok "$t" || mal "$t"; }
titulo "Infraestructura"
N=$(kubectl get nodes --no-headers | grep -cw Ready); [ "$N" -ge 4 ] && ok "$N nodos listos" || mal "Solo $N nodos listos"
# Los agentes de Jenkins (ticketera-fase3-*) no cuentan.
P=$(kubectl get pods -A --no-headers | grep -vE ' (Running|Completed) |ticketera-fase3-' ); [ -z "$P" ] && ok "Todos los pods corriendo" || { mal "Pods con problemas:"; echo "$P"; }
si "Kafka listo" kubectl -n datos wait kafka/ticketera --for=condition=Ready --timeout=5s
[ "${1:-}" = --drift ] && si "Terraform sin drift" terraform -chdir="$FASE3/infra/terraform" plan -input=false -detailed-exitcode
titulo "Acceso público: https://$PUBLIC_HOST"
si "TLS de confianza y web en línea" curl -sf -m 10 "https://$PUBLIC_HOST/"
D=$(echo | openssl s_client -connect "$PUBLIC_HOST:443" -servername "$PUBLIC_HOST" 2>/dev/null | openssl x509 -noout -enddate | cut -d= -f2); echo "       el certificado vence: $D"
si "HTTP redirige a HTTPS" bash -c "curl -s -m 10 -o /dev/null -w '%{redirect_url}' http://$PUBLIC_HOST/ | grep -q ^https"
si "Keycloak responde" curl -sf -m 10 "https://$PUBLIC_HOST/auth/realms/ticketera/.well-known/openid-configuration"
"$(dirname "$0")/qr.sh" || FALLAS=$((${FALLAS:-0}+1))
titulo "Observabilidad"
# Una réplica nueva tarda en arrancar: espera hasta 1 minuto antes de darla por caída.
for _ in 1 2 3 4 5 6; do B=$(prom objetivos | grep -c '^down'); [ "$B" = 0 ] && break; sleep 10; done
 [ "$B" = 0 ] && ok "Prometheus lee todos los objetivos" || { mal "Objetivos caídos"; prom objetivos | grep '^down'; }
S=$(comprar); echo "$S"; T=$(sed -n 's/.*trace_id=//p' <<<"$S" | tr -d '\r'); C=$(sed -E 's/(.{8})(.{4})(.{4})(.{4})(.{12})/\1-\2-\3-\4-\5/' <<<"$T")
sleep 12; export MSYS2_ARG_CONV_EXCL=/api; S=/api/v1/namespaces/observabilidad/services
Q=$("$PY" -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1]))' "{namespace=\"aplicacion\"} | correlation_id=\"$C\"")
L=$(kubectl get --raw "$S/loki-gateway:80/proxy/loki/api/v1/query_range?query=$Q&since=10m" | "$PY" -c 'import json,sys;print(sum(len(s["values"]) for s in json.load(sys.stdin)["data"]["result"]))' | tr -d '\r')
[ "${L:-0}" -gt 5 ] && ok "Loki: $L logs de la compra" || mal "Loki: ${L:-0} logs de la compra"
J=$(kubectl get --raw "$S/jaeger:16686/proxy/api/traces/$T" 2>/dev/null | "$PY" -c 'import json,sys;t=json.load(sys.stdin)["data"][0];print(len(t["spans"]),*sorted({p["serviceName"] for p in t["processes"].values()}))' | tr -d '\r')
grep -q 'inventory monolito payments' <<<"$J" && ok "Jaeger: $J" || mal "Jaeger: traza incompleta ($J)"
si "Grafana responde" curl -sf -m 10 "https://$PUBLIC_HOST/grafana/api/health"
[ "$(valor 'sum(increase(alertmanager_notifications_failed_total{integration="discord"}[1h]))')" = 0 ] && ok "Discord: ningún envío fallido en la última hora" || mal "Discord: hay envíos fallidos"
titulo "Alertas activas"; prom alertas | grep Discord || echo "       ninguna"
titulo "Resultado: $([ "${FALLAS:-0}" = 0 ] && echo 'TODO BIEN' || echo "$FALLAS problema(s)")"; exit "$((${FALLAS:-0} > 0))"
