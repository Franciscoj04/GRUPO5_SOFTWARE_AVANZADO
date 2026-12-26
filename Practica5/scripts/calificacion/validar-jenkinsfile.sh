#!/usr/bin/env bash
# Pide a Jenkins que valide el Jenkinsfile local, sin commit ni build. Uso: validar-jenkinsfile.sh [archivo]
source "$(dirname "$0")/lib.sh"
archivo="${1:-Practica5/Jenkinsfile}"
salida=$(en_jenkins --data-urlencode jenkinsfile /pipeline-model-converter/validate < "$archivo")
echo "$salida"; grep -q 'successfully validated' <<<"$salida"
