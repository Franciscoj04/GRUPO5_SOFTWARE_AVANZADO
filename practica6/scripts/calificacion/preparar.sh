#!/usr/bin/env bash
# Revisión previa a la calificación: todo sano, sin fallas activas y con notificaciones. No cambia nada.
. "$(dirname "$0")/lib.sh"
titulo "Pods"
for n in $NS $MON $OBS; do
  M="$(kubectl get deploy,sts -n "$n" --no-headers | awk '{split($2,a,"/"); if (a[1]!=a[2] || a[2]==0) print $1" "$2}')"
  [ -z "$M" ] && ok "namespace $n completo" || bad "$n: $M"
done
[ "$(kubectl get deploy consumidor -n $NS -o jsonpath='{.spec.replicas}' 2>/dev/null || true)" -gt 0 ] 2>/dev/null \
  && bad "consumidor de la Práctica 3 activo (parte la traza): kubectl scale deploy/consumidor -n $NS --replicas=0" || ok "sin consumidores ajenos en el grupo pagos"

titulo "Sin fallas activas"
for s in $SERVICIOS; do
  E="$(kubectl get deploy "$s" -n $NS -o jsonpath='{range .spec.template.spec.containers[0].env[*]}{.name}={.value} {end}')"
  C="$(kubectl get cm "$s-config" -n $NS -o jsonpath='{.data.FAULT_ENABLED}')"
  [ -z "$E" ] && [ "$C" = false ] && ok "$s limpio" || bad "$s con cambios: ${E}FAULT_ENABLED(ConfigMap)=$C -> ./scripts/calificacion/restaurar.sh"
done

titulo "Prometheus y Alertmanager"
for s in $SERVICIOS; do prom "up{job=\"$s\"} == 1" | grep -q '=>' && ok "target $s UP" || bad "target $s"; done
ruta_actual | grep -q 'receiver: discord' && ok "ruta hacia Discord" || bad "ruta de Alertmanager alterada"
kubectl get secret alertmanager-discord -n $MON -o jsonpath='{.data.webhook-url}' | base64 -d | grep -qE '^https://(discord|discordapp)\.com/api/webhooks/' \
  && ok "webhook de Discord configurado" || bad "falta el webhook: DISCORD_WEBHOOK_URL='https://...' ./scripts/desplegar.sh"
A="$(prom 'count by (alertname) (ALERTS{alertstate="firing",team="ticketera"})')"
[ -z "$A" ] && ok "sin alertas de la ticketera activas" || { echo "  [AVISO] alertas activas (se resuelven solas en unos minutos):"; echo "$A"; }

titulo "Grafana"
D="$(kubectl get cm -n $MON -l grafana_datasource=1 -o name; kubectl get cm -n $MON -l grafana_dashboard=1 -o name)"
for c in datasource-loki datasource-jaeger dashboard-negocio dashboard-servicios dashboard-kubernetes; do grep -q "$c$" <<<"$D" && ok "$c" || bad "falta $c"; done
hay_trafico
[ "${FALLOS:-0}" -eq 0 ] && echo "LISTO PARA CALIFICAR" || { echo "HAY $FALLOS PENDIENTES"; exit 1; }
