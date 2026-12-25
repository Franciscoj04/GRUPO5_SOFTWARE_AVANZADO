#!/usr/bin/env bash
# Envía una alerta de prueba a Alertmanager para confirmar Discord sin esperar a una falla real (unos 40 s).
. "$(dirname "$0")/lib.sh"
kubectl port-forward -n $MON svc/monitoring-kube-prometheus-alertmanager 19093:9093 >/dev/null 2>&1 & P=$!
trap 'kill $P 2>/dev/null' EXIT; sleep 3
total(){ curl -s localhost:19093/metrics | awk -v m="$1" 'index($0,m"{") && /integration="discord"/ {t+=$NF} END{print t+0}'; }
E0=$(total alertmanager_notifications_total); F0=$(total alertmanager_notifications_failed_total)
curl -fs -XPOST localhost:19093/api/v2/alerts -H 'Content-Type: application/json' -d "[{\"labels\":{\"alertname\":\"PruebaDeNotificacion\",\"service\":\"prueba-$RANDOM\",\"severity\":\"info\",\"team\":\"ticketera\"},\"annotations\":{\"summary\":\"Prueba de notificación\",\"description\":\"No es una falla real\",\"dashboard_url\":\"http://localhost:3000/d/p6-negocio\"}}]" \
  || { echo "Alertmanager no respondió"; exit 1; }
echo "Enviada. Alertmanager agrupa durante 30 s antes de notificar..."
for _ in $(seq 25); do sleep 2; E1=$(total alertmanager_notifications_total); [ "$E1" -gt "$E0" ] && break; done
sleep 3; F1=$(total alertmanager_notifications_failed_total)
if [ "$F1" -gt "$F0" ]; then echo "FALLÓ el envío: el webhook es incorrecto o no hay internet"; exit 1
elif [ "$E1" -gt "$E0" ]; then echo "ENVIADA. Confirma el mensaje en el canal de Discord."
else echo "NO se intentó enviar: la ruta de Alertmanager está mal (falla5-alertmanager.sh corregir)"; exit 1; fi
