#!/usr/bin/env bash
# Abre el túnel IAP al API de Kubernetes y deja listo el kubeconfig. Dejar abierto en su propia terminal.
#   ./scripts/gcp/tunel.sh          (usa cp-1; si está apagado:  ./tunel.sh cp-2 us-central1-b)
#   export KUBECONFIG=~/.kube/ticketera-gcp     en la terminal de trabajo
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
NODO="${1:-cp-1}"; ZONA="${2:-us-central1-a}"; PUERTO="${3:-6443}"; CONFIG="${4:-$HOME/.kube/ticketera-gcp}"
mkdir -p ~/.kube
sed "s|https://k8scp:8443|https://localhost:$PUERTO|" "$ROOT/infra/ansible/salida/admin.conf" > "$CONFIG"
chmod 600 "$CONFIG"
exec gcloud compute start-iap-tunnel "$NODO" 6443 --local-host-port=localhost:$PUERTO --zone="$ZONA"
