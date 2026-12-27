#!/usr/bin/env bash
# Demo 2: un merge a main llega a producción solo tras la aprobación.
source "$(dirname "$0")/lib.sh"
git fetch -q origin develop main
titulo "Commits de develop que llegarían a main"
git --no-pager log --oneline origin/main..origin/develop -- Practica5
titulo "Lo que corre ahora en produccion"
k get deploy -n produccion -o custom-columns='SERVICIO:.metadata.name,IMAGEN:.spec.template.spec.containers[0].image'
cat <<T

1. Abrir el PR hacia main y unirlo: $(url_repo)/compare/main...develop?expand=1
2. El build se detiene en "Aprobar producción": repetir este script muestra que produccion no cambió.
3. En Jenkins pulsar "Desplegar" y comprobar el nuevo tag con 04-estado.sh.
T
