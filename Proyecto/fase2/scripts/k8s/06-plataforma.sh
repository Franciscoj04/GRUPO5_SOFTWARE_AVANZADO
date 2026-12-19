#!/usr/bin/env bash
# Schema Registry, fachada Envoy y RBAC de Jenkins; instala Jenkins con agentes como pods.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
kubectl apply -f "$ROOT/k8s/plataforma/schema-registry.yaml"
kubectl -n plataforma rollout status deploy/schema-registry --timeout=300s
kubectl apply -f "$ROOT/k8s/plataforma/jenkins-rbac.yaml"
kubectl apply -f "$ROOT/k8s/plataforma/envoy-facade.yaml"
helm repo add jenkins https://charts.jenkins.io >/dev/null
helm upgrade --install jenkins jenkins/jenkins -n plataforma -f "$ROOT/k8s/plataforma/jenkins-values.yaml" --wait --timeout 10m
