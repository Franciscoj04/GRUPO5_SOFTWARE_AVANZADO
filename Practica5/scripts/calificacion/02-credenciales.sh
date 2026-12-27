#!/usr/bin/env bash
# Crea o reemplaza las credenciales en Jenkins. Uso: 02-credenciales.sh [ghcr|cluster|todas]
# Los tokens van directo a Jenkins: no se muestran, no se guardan en archivos ni en el historial.
source "$(dirname "$0")/lib.sh"
cual="${1:-todas}"
[[ "$cual" =~ ^(ghcr|cluster|todas)$ ]] || error "uso: $0 [ghcr|cluster|todas]"

IMPORTES='import com.cloudbees.plugins.credentials.*
import com.cloudbees.plugins.credentials.domains.Domain
import com.cloudbees.plugins.credentials.impl.UsernamePasswordCredentialsImpl
import org.jenkinsci.plugins.plaincredentials.impl.StringCredentialsImpl
import hudson.util.Secret
def texto = { new String(it.decodeBase64(), "UTF-8") }
def guardar = { c ->
  def p = SystemCredentialsProvider.instance
  p.credentials.findAll { it.id == c.id }.each { p.store.removeCredentials(Domain.global(), it) }
  p.store.addCredentials(Domain.global(), c)
  println "Credencial guardada: ${c.id}"
}'
b64() { printf '%s' "$1" | base64 | tr -d '\r\n'; }

if [[ "$cual" != cluster ]]; then
  titulo "Token de GHCR (cuenta dueña de las imágenes, permiso write:packages)"
  read -r -p "Usuario de GitHub [Franciscoj04]: " usuario; usuario="${usuario:-Franciscoj04}"
  read -r -s -p "Token (no se muestra al escribir): " token; echo
  [ -n "$token" ] || error "token vacío"
  [[ "$token" =~ ^[A-Za-z0-9_]+$ ]] || error "el token tiene caracteres inesperados: cópielo de nuevo"
  respuesta=$(printf 'header = "Authorization: Bearer %s"\n' "$token" | curl -s -i -K - https://api.github.com/user | tr -d '\r')
  echo "$respuesta" | head -1 | grep -q ' 200' || error "GitHub rechazó el token (vencido, revocado o mal copiado)"
  echo "$respuesta" | grep -i '^x-oauth-scopes:' | grep -q 'write:packages' || error "el token no tiene write:packages (debe ser un token clásico)"
  duenio=$(echo "$respuesta" | sed -nE 's/^ *"login": *"([^"]+)".*/\1/p' | head -1)
  [ "$(echo "$duenio" | tr A-Z a-z)" = "$(echo "$usuario" | tr A-Z a-z)" ] || error "el token es de $duenio, no de $usuario"
  groovy <<G
$IMPORTES
guardar(new UsernamePasswordCredentialsImpl(CredentialsScope.GLOBAL, 'ghcr', 'GitHub Container Registry', texto('$(b64 "$usuario")'), texto('$(b64 "$token")')))
null
G
fi

if [[ "$cual" != ghcr ]]; then
  titulo "Token del clúster (ServiceAccount jenkins-deployer, 30 días)"
  token=$(k create token jenkins-deployer -n jenkins --duration=720h)
  groovy <<G
$IMPORTES
guardar(new StringCredentialsImpl(CredentialsScope.GLOBAL, 'k8s-deployer-token', 'ServiceAccount jenkins-deployer', Secret.fromString(texto('$(b64 "$token")'))))
null
G
fi
