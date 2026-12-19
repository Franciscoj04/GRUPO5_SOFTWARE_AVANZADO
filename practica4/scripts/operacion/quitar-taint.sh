#!/usr/bin/env bash
# Ejecutar en cp. Retira el taint node-role.kubernetes.io/control-plane:NoSchedule.
# Efecto: el scheduler deja de rechazar pods normales en cp, así cp también ejecuta cargas.
# Es idempotente: si el taint ya no existe, no hace nada.
set -euo pipefail

if kubectl get node cp -o jsonpath='{.spec.taints[*].key}' | grep -q 'node-role.kubernetes.io/control-plane'; then
  kubectl taint nodes cp node-role.kubernetes.io/control-plane-
else
  echo "El taint ya no está en cp."
fi
kubectl describe node cp | grep -i '^Taints'
