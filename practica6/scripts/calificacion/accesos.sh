#!/usr/bin/env bash
# Abre Grafana (3000) y la API de Órdenes (8081). Se reconecta solo cuando un pod se reinicia. Ctrl+C para cerrar.
. "$(dirname "$0")/lib.sh"
echo "Grafana:  http://localhost:3000   usuario: admin"
echo "Clave:    $(kubectl get secret monitoring-grafana -n $MON -o jsonpath='{.data.admin-password}' | base64 -d)"
echo "Órdenes:  http://localhost:8081"
echo "Dashboards: /d/p6-servicios-red  /d/p6-kubernetes  /d/p6-negocio"
echo "Deja esta terminal abierta."
trap 'trap - EXIT INT TERM; kill 0' EXIT INT TERM
abrir(){ while true; do kubectl port-forward -n "$1" "svc/$2" "$3" >/dev/null 2>&1; sleep 1; done; }
abrir $MON monitoring-grafana 3000:80 &
abrir $NS ordenes 8081:8081 &
wait
