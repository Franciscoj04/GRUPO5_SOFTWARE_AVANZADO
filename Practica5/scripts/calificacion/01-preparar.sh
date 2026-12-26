#!/usr/bin/env bash
# Crea el clúster (si no existe), los namespaces, el RBAC y Jenkins.
source "$(dirname "$0")/lib.sh"
for t in docker kind kubectl helm git curl; do command -v "$t" >/dev/null || error "falta instalar $t"; done
docker info >/dev/null 2>&1 || error "Docker no está encendido"
helm version --short | grep -q '^v3' || error "se necesita Helm 3 (Helm 4 cambia el parámetro --atomic)"

titulo "Clústeres encendidos (cada uno consume memoria)"
docker ps --filter label=io.x-k8s.kind.cluster --format '{{.Label "io.x-k8s.kind.cluster"}}' | sort | uniq -c

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then echo "El clúster $CLUSTER ya existe"; else kind create cluster --name "$CLUSTER"; fi
kubectl config use-context "$CONTEXTO"
./Practica5/scripts/preparar-infra.sh

rotos=$(k logs -n jenkins jenkins-0 -c jenkins | grep -c "Failed Loading plugin" || true)
[ "$rotos" = 0 ] || error "$rotos plugins no cargaron: revise jenkins/values.yaml"
echo "Jenkins listo. Siguiente paso: 02-credenciales.sh"
