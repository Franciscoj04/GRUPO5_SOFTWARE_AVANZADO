#!/usr/bin/env bash
# Muestra el acceso y abre el puerto. Dejar esta terminal abierta (Ctrl+C para cerrar).
source "$(dirname "$0")/lib.sh"
echo "http://localhost:${PUERTO:-8080}   usuario: admin"
echo "contraseña: $(k get secret -n jenkins jenkins -o jsonpath='{.data.jenkins-admin-password}' | base64 -d)"
k port-forward -n jenkins service/jenkins "${PUERTO:-8080}:8080"
