#!/usr/bin/env bash
# Deja todo como está en el repositorio, sin importar qué se rompió. Tarda de 1 a 3 minutos.
. "$(dirname "$0")/lib.sh"
titulo "Targets, reglas, datasources y dashboards"
kubectl apply -f k8s/servicemonitors.yaml -f k8s/prometheusrule.yaml -f k8s/datasource-loki.yaml -f k8s/datasource-jaeger.yaml \
  -f dashboards/negocio-configmap.yaml -f dashboards/servicios-configmap.yaml -f dashboards/kubernetes-configmap.yaml | grep -v unchanged
titulo "Collector";  ./scripts/calificacion/falla2-collector.sh corregir
titulo "Servicios";  for s in $SERVICIOS; do restaurar_servicio "$s"; done
titulo "Alertmanager y datasource de Prometheus"; helm_monitoring || { echo "Helm falló (ver arriba)"; exit 1; }; esperar_ruta discord
echo; echo "Restaurado. Comprueba con ./scripts/calificacion/preparar.sh"
