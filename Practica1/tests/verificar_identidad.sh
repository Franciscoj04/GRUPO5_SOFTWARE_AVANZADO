#  Cómo usarlo (con "docker compose up" corriendo en otra terminal):
#        chmod +x tests/verificar_identidad.sh      (solo la primera vez)
#        ./tests/verificar_identidad.sh
#
#  En Windows ejecútalo desde Git Bash o WSL (necesita bash, curl y base64).
# =============================================================================

# Nos movemos a la carpeta raíz del proyecto (un nivel arriba de scripts/).
cd "$(dirname "$0")/.."

# Si existe el archivo .env, cargamos sus variables (para usar el mismo secreto).
if [ -f .env ]; then
  set -a      # "todo lo que se defina ahora se exporta"
  . ./.env    # lee el archivo .env
  set +a
fi

# ---- Direcciones y datos que vamos a usar -----------------------------------
KC_URL="${KC_HOSTNAME:-http://localhost:8080}"
REALM_URL="$KC_URL/realms/${REALM_NAME:-ticketera}"
TOKEN_URL="$REALM_URL/protocol/openid-connect/token"
SECRETO_REPORTES="${REPORTES_CLIENT_SECRET:?Falta REPORTES_CLIENT_SECRET en .env}"
PASS_COMPRADOR="${TEST_COMPRADOR_PASSWORD:?Falta TEST_COMPRADOR_PASSWORD en .env}"
PASS_ORGANIZADOR="${TEST_ORGANIZADOR_PASSWORD:?Falta TEST_ORGANIZADOR_PASSWORD en .env}"
PASS_ADMIN="${TEST_ADMIN_PASSWORD:?Falta TEST_ADMIN_PASSWORD en .env}"

# Contadores para el resumen final.
BIEN=0
MAL=0

# ---- Funciones pequeñas ------------------------------------------------------

# Imprime una prueba correcta.
ok() {
  echo "  [OK]    $1"
  BIEN=$((BIEN + 1))
}

# Imprime una prueba fallida.
fallo() {
  echo "  [FALLO] $1"
  MAL=$((MAL + 1))
}

# De la respuesta JSON de Keycloak, saca solo el valor de "access_token".
sacar_token() {
  sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p'
}

# Pide un token con usuario y contraseña (atajo solo para pruebas).
#   Uso: pedir_token_usuario USUARIO CLAVE [CLIENTE]
pedir_token_usuario() {
  local cliente="${3:-ticketera-web}"
  curl -s -X POST "$TOKEN_URL" \
    -d "grant_type=password" \
    -d "client_id=$cliente" \
    -d "username=$1" \
    -d "password=$2" | sacar_token
}

# Un token JWT tiene 3 partes separadas por puntos:  cabecera.CONTENIDO.firma
# Esta función toma el CONTENIDO (la parte 2) y lo convierte en texto legible.
leer_contenido() {
  local parte
  parte=$(echo "$1" | cut -d. -f2)          # 1) quedarnos con la parte 2
  parte=$(echo "$parte" | tr '_-' '/+')     # 2) pasar de Base64URL a Base64 normal
  # 3) Base64 exige que el largo sea múltiplo de 4: se rellena con "=".
  case $(( ${#parte} % 4 )) in
    2) parte="${parte}==" ;;
    3) parte="${parte}=" ;;
  esac
  echo "$parte" | base64 --decode 2>/dev/null   # 4) decodificar
}

# Revisa el contenido de un token: emisor, audiencia, rol y duración.
#   Uso: revisar_token NOMBRE TOKEN ROL_ESPERADO
revisar_token() {
  local nombre="$1"
  local contenido
  contenido=$(leer_contenido "$2")
  local rol="$3"

  # (a) "iss" = quién emitió el token. Debe ser nuestro realm.
  if echo "$contenido" | grep -q "\"iss\":\"$REALM_URL\""; then
    ok "$nombre: el emisor (iss) es $REALM_URL"
  else
    fallo "$nombre: el emisor (iss) NO es el esperado"
  fi

  # (b) "aud" = para quién es el token. Debe incluir catalogo-service.
  #     Puede venir como texto simple o como lista, por eso el patrón es un poco largo.
  if echo "$contenido" | grep -Eq '"aud":(\[[^]]*)?"catalogo-service"'; then
    ok "$nombre: la audiencia (aud) incluye catalogo-service"
  else
    fallo "$nombre: la audiencia (aud) NO incluye catalogo-service"
  fi

  # (c) Rol dentro de realm_access.roles.
  if echo "$contenido" | grep -Eq "\"roles\":\[[^]]*\"$rol\""; then
    ok "$nombre: tiene el rol '$rol'"
  else
    fallo "$nombre: NO tiene el rol '$rol'"
  fi

  # (d) Duración = exp (vence) - iat (emitido). Debe ser 300 segundos (5 minutos).
  local exp iat
  exp=$(echo "$contenido" | sed -n 's/.*"exp":\([0-9]*\).*/\1/p')
  iat=$(echo "$contenido" | sed -n 's/.*"iat":\([0-9]*\).*/\1/p')
  if [ -n "$exp" ] && [ -n "$iat" ] && [ $((exp - iat)) -eq 300 ]; then
    ok "$nombre: el token dura 300 segundos (5 minutos)"
  else
    fallo "$nombre: la duración del token no es de 300 segundos"
  fi
}

# =============================================================================
#  PRUEBA 1: ¿Keycloak está arriba y el realm "ticketera" existe?
# =============================================================================
echo ""
echo "== Prueba 1: Keycloak y el realm 'ticketera' =="
DISCOVERY=$(curl -s "$REALM_URL/.well-known/openid-configuration")
if echo "$DISCOVERY" | grep -q "\"issuer\":\"$REALM_URL\""; then
  ok "el realm responde y su issuer es $REALM_URL"
else
  fallo "el realm no responde (¿Keycloak ya terminó de arrancar?)"
fi

# =============================================================================
#  PRUEBA 2: ¿Keycloak publica sus llaves públicas (JWKS)?
# =============================================================================
echo ""
echo "== Prueba 2: llaves públicas (JWKS) =="
JWKS=$(curl -s "$REALM_URL/protocol/openid-connect/certs")
if echo "$JWKS" | grep -q '"use":"sig"'; then
  ok "el endpoint de llaves públicas devuelve llaves de firma"
else
  fallo "no se encontraron llaves de firma en el JWKS"
fi

# =============================================================================
#  PRUEBA 3: Los 3 usuarios pueden iniciar sesión y su token es correcto
# =============================================================================
echo ""
echo "== Prueba 3: usuarios de prueba =="

TOKEN_COMPRADOR=$(pedir_token_usuario "comprador1" "$PASS_COMPRADOR")
if [ -n "$TOKEN_COMPRADOR" ]; then
  ok "comprador1 obtuvo su token"
  revisar_token "comprador1" "$TOKEN_COMPRADOR" "comprador"
else
  fallo "comprador1 NO pudo obtener token"
fi

TOKEN_ORGANIZADOR=$(pedir_token_usuario "organizador1" "$PASS_ORGANIZADOR")
if [ -n "$TOKEN_ORGANIZADOR" ]; then
  ok "organizador1 obtuvo su token"
  revisar_token "organizador1" "$TOKEN_ORGANIZADOR" "organizador"
else
  fallo "organizador1 NO pudo obtener token"
fi

TOKEN_ADMIN=$(pedir_token_usuario "admin1" "$PASS_ADMIN")
if [ -n "$TOKEN_ADMIN" ]; then
  ok "admin1 obtuvo su token"
  revisar_token "admin1" "$TOKEN_ADMIN" "administrador"
else
  fallo "admin1 NO pudo obtener token"
fi

# =============================================================================
#  PRUEBA 4: El servicio de Reportes obtiene token con Client Credentials
# =============================================================================
echo ""
echo "== Prueba 4: cliente reportes-service (Client Credentials) =="
TOKEN_REPORTES=$(curl -s -X POST "$TOKEN_URL" \
  -d "grant_type=client_credentials" \
  -d "client_id=reportes-service" \
  -d "client_secret=$SECRETO_REPORTES" | sacar_token)

if [ -n "$TOKEN_REPORTES" ]; then
  ok "reportes-service obtuvo su token (sin ninguna persona de por medio)"
  # Su "cuenta de servicio" tiene el rol comprador, suficiente para ListarEventos.
  revisar_token "reportes-service" "$TOKEN_REPORTES" "comprador"
else
  fallo "reportes-service NO obtuvo token (¿el secreto del .env es el correcto?)"
fi

# =============================================================================
#  PRUEBA 5: El cliente de prueba "sin audiencia" NO trae catalogo-service
# =============================================================================
echo ""
echo "== Prueba 5: cliente de prueba sin audiencia =="
TOKEN_SIN_AUD=$(pedir_token_usuario "comprador1" "$PASS_COMPRADOR" "ticketera-sin-audiencia")
if [ -z "$TOKEN_SIN_AUD" ]; then
  fallo "no se pudo obtener el token del cliente sin audiencia"
else
  CONTENIDO_SIN_AUD=$(leer_contenido "$TOKEN_SIN_AUD")
  if echo "$CONTENIDO_SIN_AUD" | grep -q "catalogo-service"; then
    fallo "este token SÍ trae catalogo-service (no debería)"
  else
    ok "este token NO trae catalogo-service (el Catálogo lo rechazará, como se quiere)"
  fi
fi

# =============================================================================
#  PRUEBA 6: PostgreSQL tiene la tabla con los datos de ejemplo
# =============================================================================
echo ""
echo "== Prueba 6: PostgreSQL =="
CUENTA=$(docker compose exec -T postgres psql \
  -U "${POSTGRES_USER:-catalogo}" -d "${POSTGRES_DB:-catalogo}" \
  -tAc "SELECT count(*) FROM eventos" 2>/dev/null | tr -d '[:space:]')
if [ -n "$CUENTA" ] && [ "$CUENTA" -ge 1 ] 2>/dev/null; then
  ok "la tabla 'eventos' existe y tiene $CUENTA evento(s)"
else
  fallo "no se encontró la tabla 'eventos' con datos (resultado: '${CUENTA:-vacío}')"
fi

# ---- Resumen -----------------------------------------------------------------
echo ""
echo "RESUMEN: $BIEN pruebas correctas, $MAL fallidas"
if [ "$MAL" -eq 0 ]; then
  echo "Todo bien: tu parte (Persona A) está lista."
  exit 0
else
  echo "Hay fallos: revisa la tabla de errores comunes de docs/integracion-persona-a.md"
  exit 1
fi
