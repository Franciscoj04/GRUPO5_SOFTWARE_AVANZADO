#!/usr/bin/env bash
# Falla 5: rompe la ruta de Alertmanager (las alertas van a un receptor vacío). Uso: falla5-alertmanager.sh romper|ver|corregir
. "$(dirname "$0")/lib.sh"
case "${1:-}" in
  romper) N="$(ruta_actual | sed 's/receiver: discord/receiver: "null"/' | base64 | tr -d '\r\n')"
          kubectl patch secret $AM_SECRET -n $MON --type merge -p "{\"data\":{\"alertmanager.yaml\":\"$N\"}}"; esperar_ruta null;;
  ver) titulo "Alertas de la ticketera en Prometheus"; prom 'max by (alertname, service, alertstate) (ALERTS{team="ticketera"})'
       titulo "Segundos desde el último cambio de configuración"; prom 'time() - max(alertmanager_config_last_reload_success_timestamp_seconds)'
       titulo "Envíos fallidos a Discord en 15 min (mayor que 0: webhook incorrecto)"; prom 'sum(increase(alertmanager_notifications_failed_total{integration="discord"}[15m]))'
       titulo "Rutas (debe aparecer receiver: discord)"; ruta_actual | sed -n '/^route:/,/^[a-z]*:$/p' | grep -E 'receiver|matchers|team'
       titulo "Receptor que Alertmanager tiene cargado"; echo "  $(ruta_cargada)"
       echo "Grafana > Alerting: la alerta está en Firing, pero Discord no recibe nada.";;
  corregir) helm_monitoring || { echo "Helm falló (ver arriba)"; exit 1; }; esperar_ruta discord; echo "Comprueba con prueba-discord.sh";;
  *) uso "romper|ver|corregir";;
esac
