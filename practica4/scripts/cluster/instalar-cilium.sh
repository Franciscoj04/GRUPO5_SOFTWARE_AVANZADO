#!/usr/bin/env bash
# Ejecutar en cp después de kubeadm init.
set -euo pipefail

command -v kubectl >/dev/null || { echo "kubectl no está instalado."; exit 1; }
kubectl get nodes >/dev/null

if command -v cilium >/dev/null; then
  CILIUM=cilium
elif [[ -x "$HOME/.local/bin/cilium" ]]; then
  CILIUM="$HOME/.local/bin/cilium"
else
  ARCH=$(uname -m)
  case "$ARCH" in
    x86_64) CILIUM_ARCH="amd64" ;;
    aarch64) CILIUM_ARCH="arm64" ;;
    *) echo "Arquitectura no soportada: $ARCH"; exit 1 ;;
  esac
  CILIUM_VERSION=$(curl -fsSL https://raw.githubusercontent.com/cilium/cilium-cli/main/stable.txt)
  mkdir -p "$HOME/.local/bin"
  curl -fL "https://github.com/cilium/cilium-cli/releases/download/${CILIUM_VERSION}/cilium-linux-${CILIUM_ARCH}.tar.gz" \
    | tar -xz -C "$HOME/.local/bin"
  CILIUM="$HOME/.local/bin/cilium"
fi

"$CILIUM" install \
  --set k8sServiceHost=k8scp \
  --set k8sServicePort=6443 \
  --set ipam.mode=kubernetes
"$CILIUM" status --wait
