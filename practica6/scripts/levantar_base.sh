#!/usr/bin/env bash
# Infraestructura base: kind + Strimzi/Kafka + Apicurio + Redis (manifiestos de la Práctica 3).
# Uso (Git Bash, desde practica6): ./scripts/levantar_base.sh
# No aplica 06-apps.yaml de la Práctica 3: su "consumidor" usa el mismo grupo "pagos", le quitaría
# particiones al servicio Pagos y, como no propaga traceparent, partiría la traza.
set -euo pipefail
cd "$(dirname "$0")/.."
CLUSTER="${CLUSTER:-ticketera-cluster}"
NS=ticketera
P3="../Practica 3/k8s"
STRIMZI_URL="${STRIMZI_URL:-https://strimzi.io/install/latest?namespace=$NS}"

for c in docker kubectl kind; do command -v "$c" >/dev/null || { echo "Falta $c"; exit 1; }; done
docker info >/dev/null 2>&1 || { echo "Docker no está corriendo"; exit 1; }

if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  echo "El clúster $CLUSTER ya existe"
else
  kind create cluster --name "$CLUSTER" --wait 120s
fi
kubectl config use-context "kind-$CLUSTER"

kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f -
if ! kubectl get deployment strimzi-cluster-operator -n "$NS" >/dev/null 2>&1; then
  kubectl create -f "$STRIMZI_URL" -n "$NS"
fi
kubectl rollout status deployment/strimzi-cluster-operator -n "$NS" --timeout=300s

kubectl apply -f "$P3/01-kafka-nodepool.yaml"
# Si Kafka ya existe no se reaplica: k8s/kafka-exporter.yaml le agrega el exporter y esto lo quitaría.
kubectl get kafka ticketera-kafka -n "$NS" >/dev/null 2>&1 || kubectl apply -f "$P3/02-kafka-cluster.yaml"
kubectl wait kafka/ticketera-kafka --for=condition=Ready --timeout=600s -n "$NS"
kubectl apply -f "$P3/03-kafka-topics.yaml" -f "$P3/04-apicurio-registry.yaml" -f "$P3/05-redis.yaml"
kubectl rollout status deploy/apicurio-registry deploy/redis -n "$NS" --timeout=300s
echo "Base lista. Siguiente paso: ./scripts/desplegar.sh"
