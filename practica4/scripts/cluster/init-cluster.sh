#!/usr/bin/env bash
# Ejecutar en cp como usuario normal. El usuario debe tener sudo activo.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
CONFIG="$ROOT_DIR/kubeadm-config.yaml"

[[ "$(hostname)" == "cp" ]] || { echo "Este script debe ejecutarse en el nodo cp."; exit 1; }
[[ -r "$CONFIG" ]] || { echo "No existe $CONFIG"; exit 1; }

if sudo test -f /etc/kubernetes/admin.conf; then
  echo "El control plane ya está inicializado."
else
  sudo kubeadm init --config "$CONFIG" --skip-token-print
fi

mkdir -p "$HOME/.kube"
sudo install -o "$USER" -g "$USER" -m 600 /etc/kubernetes/admin.conf "$HOME/.kube/config"

kubectl get nodes
