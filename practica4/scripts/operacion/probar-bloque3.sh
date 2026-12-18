#!/usr/bin/env bash
# Pruebas del bloque de Operación. Ejecutar en cp con kubectl configurado.
#   ./probar-bloque3.sh antes     despliega, prueba el acceso y guarda la evidencia "antes"
#   (reiniciar las DOS VM con: sudo reboot, sin tocar nada más)
#   ./probar-bloque3.sh despues   espera a que el clúster se recupere y guarda la evidencia "despues"
#   ./probar-bloque3.sh drain     ensayo: vacía worker1, muestra el efecto y lo restaura
set -uo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OP="$DIR/scripts/operacion"
FASE="${1:-}"

nodos_ready() { [[ "$(kubectl get nodes --no-headers 2>/dev/null | awk '$2=="Ready"' | wc -l)" == "2" ]]; }
esperar() { # $1 descripción, $2 segundos, resto: comando
  local d="$1" t="$2"; shift 2; local fin=$((SECONDS+t))
  until "$@"; do (( SECONDS < fin )) || { echo "TIEMPO AGOTADO esperando: $d"; return 1; }; sleep 5; done
  echo "OK: $d"
}
pods_ok() { [[ "$(kubectl get pods -l app=ticketera-web --no-headers 2>/dev/null | awk '$3=="Running" && $2=="1/1"' | wc -l)" == "3" ]]; }

case "$FASE" in
  antes)
    nodos_ready || { echo "Los dos nodos deben estar Ready antes de empezar."; kubectl get nodes; exit 1; }
    "$DIR/scripts/desplegar.sh" || exit 1
    esperar "3 pods Running" 120 pods_ok || exit 1
    "$OP/probar-acceso.sh" || { echo "FALLO el acceso por NodePort"; exit 1; }
    "$OP/evidencia-reinicio.sh" antes
    echo; echo ">>> Ahora reinicia AMBAS VM (sudo reboot en cp y en worker1) y NO toques nada."
    echo ">>> Cuando cp responda por SSH:  ./probar-bloque3.sh despues"
    ;;
  despues)
    esperar "API server responde" 300 kubectl get nodes >/dev/null 2>&1 || exit 1
    esperar "cp y worker1 Ready" 300 nodos_ready || { kubectl get nodes; exit 1; }
    esperar "3 pods Running" 300 pods_ok || { kubectl get pods -o wide; exit 1; }
    "$OP/evidencia-reinicio.sh" despues
    echo; echo "Recuperación OK. Guardar docs/evidencias/reinicio-antes.txt y reinicio-despues.txt."
    ;;
  drain)
    echo "## Antes";    kubectl get nodes; kubectl get pods -l app=ticketera-web -o wide
    kubectl drain worker1 --ignore-daemonsets --delete-emptydir-data --timeout=120s
    sleep 10
    echo "## Con worker1 vaciado"; kubectl get nodes; kubectl get pods -l app=ticketera-web -o wide
    kubectl uncordon worker1
    kubectl rollout restart deployment/ticketera-web
    esperar "3 pods Running" 120 pods_ok
    echo "## Restaurado"; kubectl get nodes; kubectl get pods -l app=ticketera-web -o wide
    ;;
  *) echo "Uso: $0 <antes|despues|drain>"; exit 1 ;;
esac
