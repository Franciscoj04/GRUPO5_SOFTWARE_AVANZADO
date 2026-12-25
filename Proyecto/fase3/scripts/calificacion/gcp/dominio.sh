#!/usr/bin/env bash
# Cambia el dominio público cuando el calificador cree el registro A.   ./dominio.sh ticketera.ejemplo.com
# Tarda unos 5 minutos, con un corte breve del login. Para volver: ./dominio.sh 34-41-161-200.sslip.io
set -euo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
N="${1:?uso: ./dominio.sh DOMINIO}"; V="$PUBLIC_HOST"; IP="$(terraform -chdir="$FASE3/infra/terraform" output -raw ip_publica)"
titulo "1. ¿$N apunta a $IP?"
R="$("$PY" -c 'import socket,sys;print(socket.gethostbyname(sys.argv[1]))' "$N" 2>/dev/null | tr -d '\r')" || true
[ "$R" = "$IP" ] || { mal "Resuelve a '${R:-nada}'. Pide el registro A hacia $IP, espera la propagación y repite."; exit 1; }; ok "Sí"
titulo "2. Keycloak acepta ambos dominios"; keycloak fijar "https://$N" "https://$V"
titulo "3. Certificado y ruta pública"
helm upgrade borde "$FASE3/helm/borde" -n $PLAT --reset-then-reuse-values --set-string host="$N" --wait --timeout 5m >/dev/null
for _ in $(seq 30); do curl -s -o /dev/null -m 5 "https://$N/" && break; sleep 4; done
curl -s -o /dev/null -m 8 "https://$N/" && ok "TLS de confianza en $N" || { mal "Sin certificado: kubectl -n plataforma describe certificate ticketera-tls"; exit 1; }
titulo "4. Keycloak emite tokens con el dominio nuevo"
PUBLIC_HOST="$N" bash "$FASE3/scripts/k8s/03-edge-config.sh"
kubectl -n $PLAT rollout restart statefulset/keycloak; kubectl -n $PLAT rollout status statefulset/keycloak --timeout=300s
titulo "5. Los servicios confían en el emisor nuevo"
for s in inventory payments monolito; do
  helm get values "$s" -n $APP -o json | grep -q "$V" || { nota "$s no usa el dominio"; continue; }
  helm get values "$s" -n $APP -o yaml | sed "s/${V//./\\.}/$N/g" > "$ESTADO/$s.yaml"
  helm upgrade "$s" "$FASE3/helm/$s" -n $APP --reset-values -f "$ESTADO/$s.yaml" --atomic --wait --timeout 5m >/dev/null && ok "$s"
done
titulo "6. Grafana y enlaces de las alertas"; bash "$FASE3/scripts/k8s/08-observabilidad.sh" | tail -3
titulo "Listo: https://$N   →  ahora corre ./verificar.sh"
