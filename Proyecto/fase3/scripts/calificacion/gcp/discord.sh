#!/usr/bin/env bash
# Envía una alerta de prueba por Alertmanager a Discord (llega en unos 20 segundos).   ./discord.sh
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
kubectl -n observabilidad port-forward svc/kube-prometheus-stack-alertmanager 19093:9093 >/dev/null 2>&1 & P=$!; trap 'kill $P 2>/dev/null' EXIT; sleep 4
curl -fs -X POST localhost:19093/api/v2/alerts -H 'Content-Type: application/json' -d "[{\"labels\":{\"alertname\":\"PruebaDeNotificacion\",\"servicio\":\"prueba\",\"severity\":\"info\",\"equipo\":\"ticketera\"},\"annotations\":{\"summary\":\"Prueba de notificacion\",\"description\":\"No es una falla real\",\"panel\":\"https://$PUBLIC_HOST/grafana/d/ticketera-f3-operacion\",\"runbook\":\"docs/runbook-alertas.md\"}}]" \
  && ok "Enviada: confírmala en el canal de Discord" || mal "Alertmanager no respondió"
