#!/usr/bin/env bash
# Registry interno + configuración de los nodos kind para tirar de él por HTTP.
# Nombre de imagen (igual para Kaniko y para los pods):  registry.plataforma.svc.cluster.local:5000/ticketera-<svc>:<tag>
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"; CLUSTER="${CLUSTER:-ticketera-fase2}"; HOST="registry.plataforma.svc.cluster.local:5000"
kubectl apply -f "$ROOT/k8s/plataforma/registry.yaml"
kubectl -n plataforma rollout status sts/registry --timeout=180s
for n in $(kind get nodes --name "$CLUSTER" 2>/dev/null); do
  docker exec "$n" sh -c "mkdir -p '/etc/containerd/certs.d/$HOST' && cat > '/etc/containerd/certs.d/$HOST/hosts.toml' <<T
server = \"http://10.96.0.50:5000\"
[host.\"http://10.96.0.50:5000\"]
  capabilities = [\"pull\", \"resolve\"]
T"
done
echo "Nodos configurados. REGISTRY para el pipeline: $HOST (con REGISTRY_INSECURE=true)"
