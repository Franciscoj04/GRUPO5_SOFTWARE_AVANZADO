#!/usr/bin/env bash
# CASO 2: borran el Secret del certificado.   ./tls.sh respaldar | romper | diagnosticar | corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
R="$HOME/.kube/ticketera-tls.respaldo.json"     # fuera del repositorio: contiene la llave privada
cert() { echo | openssl s_client -connect "$PUBLIC_HOST:443" -servername "$PUBLIC_HOST" 2>/dev/null | openssl x509 -noout -issuer -subject -dates 2>/dev/null; }
case "${1:-}" in
respaldar)
  kubectl -n $PLAT get secret ticketera-tls -o json | "$PY" -c '
import json,sys
s=json.load(sys.stdin); m=s["metadata"]
s["metadata"]={k:m[k] for k in ("name","namespace","annotations","labels") if k in m}; json.dump(s,sys.stdout)' > "$R" && chmod 600 "$R"
  ok "Respaldo en $R (no subirlo a Git)" ;;
romper) [ -s "$R" ] || "$0" respaldar; titulo "Borrando el Secret"; ver kubectl -n $PLAT delete secret ticketera-tls ;;
diagnosticar)
  titulo "1. ¿Qué certificado ve el celular?"; cert
  curl -s -o /dev/null -m 10 "https://$PUBLIC_HOST/" && ok "TLS de confianza" || mal "TLS no confiable (Traefik usa su certificado por defecto)"
  titulo "2. ¿Existe el Secret?"; ver kubectl -n $PLAT get secret ticketera-tls
  titulo "3. ¿Qué hace cert-manager?"; ver kubectl -n $PLAT get certificate,certificaterequest,order,challenge
  kubectl -n $PLAT describe certificate ticketera-tls | sed -n '/^Events/,$p' | tail -6
  nota "Explicar: el Ingress referencia un Secret; cert-manager lo vigila y vuelve a pedir el certificado por HTTP-01." ;;
corregir)
  titulo "Esperando a que cert-manager lo reemita solo (normalmente menos de 1 minuto)"
  if ver kubectl -n $PLAT wait --for=condition=Ready certificate/ticketera-tls --timeout=90s && kubectl -n $PLAT get secret ticketera-tls >/dev/null; then :
  elif [ -s "$R" ]; then nota "No se emitió (¿límite de Let's Encrypt?): aplicando el respaldo"; kubectl apply -f "$R"
  else mal "Sin respaldo: kubectl -n cert-manager logs deploy/cert-manager --tail=50"; exit 1; fi
  sleep 3; cert; curl -s -o /dev/null -m 10 "https://$PUBLIC_HOST/" && ok "TLS de confianza" || mal "TLS todavía no es confiable" ;;
*) sed -n 2p "$0" ;;
esac
