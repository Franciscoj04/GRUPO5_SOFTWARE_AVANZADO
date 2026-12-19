#!/usr/bin/env bash
# Comprueba que el NodePort responde desde la IP de cada nodo y muestra la distribución.
# Uso: ./probar-acceso.sh [IP_CP] [IP_WORKER]   (desde cp o desde el anfitrión)
set -uo pipefail
CP_IP="${1:-172.16.10.10}"
W1_IP="${2:-172.16.10.11}"
PORT=30080
fallos=0

echo "## $(date -Is)"
for ip in "$CP_IP" "$W1_IP"; do
  code=$(curl -s -o /dev/null -m 5 -w '%{http_code}' "http://$ip:$PORT/" || true)
  echo "http://$ip:$PORT/ -> HTTP $code"
  [[ "$code" == "200" ]] || fallos=1
done

if command -v kubectl >/dev/null; then
  echo; kubectl get pods -l app=ticketera-web -o wide
  echo; kubectl get pods -l app=ticketera-web -o jsonpath='{range .items[*]}{.spec.nodeName}{"\n"}{end}' | sort | uniq -c
fi
exit $fallos
