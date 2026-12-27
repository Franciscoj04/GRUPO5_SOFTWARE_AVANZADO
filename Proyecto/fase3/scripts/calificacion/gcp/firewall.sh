#!/usr/bin/env bash
# CASO 5: cambian el firewall a mano (drift).   ./firewall.sh romper | diagnosticar | corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"
TF="$FASE3/infra/terraform"
case "${1:-}" in
romper) titulo "Cerrando 443 a mano"; ver gcloud compute firewall-rules update ticketera-web --allow=tcp:80 --quiet ;;
diagnosticar)
  titulo "1. ¿Responde desde internet?"; H="$(terraform -chdir="$TF" output -raw host_sslip)"
  curl -s -m 8 -o /dev/null -w 'http  %{http_code}\n' "http://$H/"; curl -s -m 8 -o /dev/null -w 'https %{http_code}  (000 = sin conexión)\n' "https://$H/"
  titulo "2. Diferencias entre el código y la nube"
  terraform -chdir="$TF" plan -input=false -no-color -detailed-exitcode | grep -vE 'Refreshing|Reading|Read complete'; RC=${PIPESTATUS[0]}
  [ "$RC" = 2 ] && mal "Hay drift (código de salida 2)" || ok "Sin diferencias (código $RC)"
  titulo "3. Reglas que existen (una creada a mano no aparece en el plan)"
  gcloud compute firewall-rules list --filter='network~/ticketera$' --format='table(name,sourceRanges.list(),allowed[].map().firewall_rule().list())' 2>/dev/null
  nota "Las de Terraform son 3: ticketera-web, ticketera-iap y ticketera-interno. Cualquier otra se borra con: gcloud compute firewall-rules delete NOMBRE" ;;
corregir) titulo "Aplicando el código"; ver terraform -chdir="$TF" apply -input=false -no-color -auto-approve | grep -E "Apply complete|Error"; "$0" diagnosticar 2>&1 | sed -n 1,5p ;;
*) sed -n 2p "$0" ;;
esac
