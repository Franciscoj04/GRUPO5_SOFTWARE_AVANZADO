#!/usr/bin/env bash
# Prueba de nodo (enunciado §3): drenar un worker mientras corre una carga de compra.
# 1) En otra terminal: k6 run tests/k6/venta_flash.js   2) Ejecutar este script.
set -euo pipefail
NODE="${1:?uso: $0 <worker>}"
echo "== Antes =="; kubectl get pods -A -o wide --field-selector spec.nodeName="$NODE" | grep -E 'aplicacion|datos|plataforma' || true
kubectl drain "$NODE" --ignore-daemonsets --delete-emptydir-data --force --timeout=300s
echo "== Después (los PDB mantienen >=1 réplica viva por servicio) =="
kubectl -n aplicacion get pods -o wide; kubectl -n datos get pods
echo "Restaurar:  kubectl uncordon $NODE"
