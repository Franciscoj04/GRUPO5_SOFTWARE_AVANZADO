#!/usr/bin/env bash
# Muestra el historial y vuelve a una revisión. Uso: rollback-manual.sh <staging|produccion> [revisión]
source "$(dirname "$0")/lib.sh"
ambiente="${1:?uso: $0 <staging|produccion> [revisión]}"; ambiente_valido "$ambiente"
h history "$RELEASE" -n "$ambiente"
revision="${2:-}"
[ -n "$revision" ] || read -r -p "Revisión a la que se quiere volver: " revision
[[ "$revision" =~ ^[1-9][0-9]*$ ]] || error "revisión inválida"
confirmar "¿Volver $ambiente a la revisión $revision?"
h rollback "$RELEASE" "$revision" -n "$ambiente" --wait --timeout 4m
h history "$RELEASE" -n "$ambiente"
