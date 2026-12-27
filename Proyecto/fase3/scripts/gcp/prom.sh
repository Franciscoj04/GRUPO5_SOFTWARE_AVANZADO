#!/usr/bin/env bash
# Consulta Prometheus o el estado de alertas desde la terminal, sin port-forward (usa el API de Kubernetes).
#   ./prom.sh 'up == 0'        ./prom.sh alertas        ./prom.sh objetivos
export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/ticketera-gcp}"
set -euo pipefail
export MSYS2_ARG_CONV_EXCL=/api   # Git Bash convertiría la ruta del API en una ruta de Windows
B=/api/v1/namespaces/observabilidad/services/kube-prometheus-stack-prometheus:9090/proxy/api/v1
PY=""; for c in python python3; do "$c" -c 'print(1)' >/dev/null 2>&1 && PY=$c && break; done
case "${1:?uso: prom.sh CONSULTA | alertas | objetivos}" in
  alertas) kubectl get --raw "$B/alerts" | "$PY" -c '
import json,sys
for a in sorted(json.load(sys.stdin)["data"]["alerts"],key=lambda a:a["state"]):
    l=a["labels"]; print(a["state"].ljust(8), "Discord" if l.get("equipo") else "       ", l["alertname"], l.get("servicio",l.get("job","")))' ;;
  objetivos) kubectl get --raw "$B/targets?state=active" | "$PY" -c '
import json,sys,collections
c=collections.Counter((t["health"],t["labels"].get("job")) for t in json.load(sys.stdin)["data"]["activeTargets"])
for k,v in sorted(c.items()): print(k[0].ljust(8),v,k[1])' ;;
  *) Q=$("$PY" -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1]))' "$1")
     kubectl get --raw "$B/query?query=$Q" | "$PY" -c '
import json,sys
r=json.load(sys.stdin)["data"]["result"]
for x in r: print(x["value"][1], x["metric"])
if not r: print("sin datos")' ;;
esac
