#!/usr/bin/env bash
# Guarda el estado del clúster antes o después de reiniciar las VM.
# Uso en cp:  ./evidencia-reinicio.sh antes   |   ./evidencia-reinicio.sh despues
set -uo pipefail
FASE="${1:-}"
[[ "$FASE" == "antes" || "$FASE" == "despues" ]] || { echo "Uso: $0 <antes|despues>"; exit 1; }
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT="$DIR/docs/evidencias/reinicio-$FASE.txt"

{
  echo "# Reinicio: estado $FASE"
  echo "## $(date -Is) · uptime desde: $(uptime -s)"
  echo; echo "### kubectl get nodes -o wide";           kubectl get nodes -o wide
  echo; echo "### kubectl get pods -A -o wide";         kubectl get pods -A -o wide
  echo; echo "### kubectl get svc";                     kubectl get svc
  echo; echo "### systemctl is-active kubelet containerd"; systemctl is-active kubelet containerd
  echo; echo "### swap activo (debe estar vacío)";      swapon --show
  echo; echo "### módulos";                             lsmod | grep -E 'overlay|br_netfilter'
  echo; echo "### acceso NodePort";                     "$DIR/scripts/operacion/probar-acceso.sh"
} 2>&1 | tee "$OUT"
echo "Guardado en $OUT"
