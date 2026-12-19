#!/usr/bin/env bash
# Namespaces por capa + metrics-server (necesario para el HPA) + storage por defecto.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
kubectl apply -f "$ROOT/k8s/base/00-namespaces.yaml"

# StorageClass por defecto (kubeadm no trae una). local-path alcanza para PVC RWO en clúster de laboratorio.
if ! kubectl get storageclass 2>/dev/null | grep -q '(default)'; then
  kubectl apply -f https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml
  kubectl patch storageclass local-path -p '{"metadata":{"annotations":{"storageclass.kubernetes.io/is-default-class":"true"}}}'
fi

# metrics-server (kubeadm usa certificados kubelet autofirmados -> --kubelet-insecure-tls)
helm repo add metrics-server https://kubernetes-sigs.github.io/metrics-server/ >/dev/null
helm upgrade --install metrics-server metrics-server/metrics-server -n kube-system \
  --set args={--kubelet-insecure-tls} --wait
kubectl top nodes || echo "(metrics-server tarda ~1 min en publicar métricas)"
