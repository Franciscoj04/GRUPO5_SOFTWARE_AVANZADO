#!/usr/bin/env bash
# Ejecutar en cp. El resultado contiene un token temporal: no subirlo al repositorio.
set -euo pipefail

sudo kubeadm token create --print-join-command
