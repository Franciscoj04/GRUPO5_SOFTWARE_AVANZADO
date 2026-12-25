#!/usr/bin/env bash
# Prepara la sesión de gcloud y la llave SSH (OS Login) y ejecuta el comando recibido.
set -euo pipefail
# Copia de la sesión del equipo anfitrión: se monta en solo lectura y no queda en la imagen.
cp -r /gcloud-host /root/gcloud
export CLOUDSDK_CONFIG=/root/gcloud CLOUDSDK_PYTHON_SITEPACKAGES=1
gcloud config set project "${PROJECT_ID:?define PROJECT_ID}" --quiet 2>/dev/null

LLAVE=/llaves/id_ed25519
[ -f "$LLAVE" ] || ssh-keygen -q -t ed25519 -N "" -C ansible-ticketera -f "$LLAVE"
gcloud compute os-login ssh-keys add --key-file="$LLAVE.pub" --ttl=12h --quiet >/dev/null
ANSIBLE_REMOTE_USER="$(gcloud compute os-login describe-profile --format='value(posixAccounts[0].username)')"
export ANSIBLE_REMOTE_USER ANSIBLE_PRIVATE_KEY_FILE="$LLAVE"
exec "$@"
