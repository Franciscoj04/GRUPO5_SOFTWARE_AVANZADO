#!/usr/bin/env bash
# CASO 3: cambian la URL de redirección de Keycloak.   ./redirect.sh romper | diagnosticar | corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
login() { curl -s -m 15 "https://$PUBLIC_HOST/auth/realms/ticketera/protocol/openid-connect/auth?client_id=ticketera-web&response_type=code&scope=openid&code_challenge_method=S256&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&redirect_uri=https%3A%2F%2F$PUBLIC_HOST%2F"; }
case "${1:-}" in
romper) titulo "Cambiando la URL de redirección"; keycloak fijar "https://url-equivocada.example" && ok "Cambiada: el login fallará" ;;
diagnosticar)
  titulo "1. ¿Qué responde Keycloak al celular?"; login | grep -oiE 'Invalid parameter: redirect_uri|id="kc-form-login"' | head -1
  titulo "2. ¿Qué URL tiene el cliente?"; keycloak ver
  titulo "3. ¿Cuál debería tener?"; echo "https://$PUBLIC_HOST/*"
  titulo "4. Registro de Keycloak"; kubectl -n $PLAT logs keycloak-0 --tail=200 | grep -i redirect | tail -2 | cut -c1-260
  nota "Explicar: Keycloak solo devuelve el código a URLs registradas, para que nadie lo robe con otra dirección." ;;
corregir) titulo "Restaurando"; keycloak fijar "https://$PUBLIC_HOST"; login | grep -q 'kc-form-login' && ok "El formulario de login vuelve a aparecer" || mal "El login sigue fallando"
  nota "A mano: https://$PUBLIC_HOST/auth/admin → realm ticketera → Clients → ticketera-web → Valid redirect URIs" ;;
*) sed -n 2p "$0" ;;
esac
