#!/usr/bin/env bash
# Demo 3: una prueba rota detiene el pipeline sin construir ni desplegar.
# La rama demo/... la ejecuta Jenkins directamente: no hace falta unirla.
source "$(dirname "$0")/lib.sh"
rama="demo/prueba-rota-$(date +%m%d%H%M%S)"
rama_con_cambio "$rama" "test(catalogo): rompe una prueba para la demostración" \
  Practica5/services/catalogo/server_test.go 's/!= 25000/!= 99999/'
cat <<T

En un minuto Jenkins ejecuta $rama. Debe fallar en "Pruebas unitarias", con las demás etapas omitidas.
Al terminar, borrar la rama: git push origin --delete $rama && git branch -D $rama
T
