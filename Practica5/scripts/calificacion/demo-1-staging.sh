#!/usr/bin/env bash
# Demo 1: un cambio en develop llega solo a staging.
source "$(dirname "$0")/lib.sh"
rama="feature/demo-cambio-$(date +%m%d%H%M%S)"
rama_con_cambio "$rama" "feat(catalogo): actualiza boletos disponibles" \
  Practica5/services/catalogo/server.go "/B-002/s/Disponibles: [0-9]+/Disponibles: $((RANDOM % 900 + 100))/"
cat <<T

1. Abrir el PR hacia develop y unirlo: $(url_repo)/compare/develop...$rama?expand=1
2. En un minuto arranca el build de develop. Solo construye catalogo.
3. Ver el resultado: bash Practica5/scripts/calificacion/04-estado.sh
T
