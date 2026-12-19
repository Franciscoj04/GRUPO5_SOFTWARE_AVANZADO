#!/usr/bin/env bash
set -e

NAMESPACE="ticketera"

echo "1. Creando namespace $NAMESPACE..."
kubectl create namespace $NAMESPACE --dry-run=client -o yaml | kubectl apply -f -

echo "2. Verificando/Instalando Strimzi Cluster Operator..."
if ! kubectl get deployment strimzi-cluster-operator -n $NAMESPACE &> /dev/null; then
  kubectl create -f "https://strimzi.io/install/latest?namespace=$NAMESPACE" -n $NAMESPACE
fi
kubectl rollout status deployment/strimzi-cluster-operator -n $NAMESPACE --timeout=180s

echo "3. Desplegando Kafka en modo KRaft..."
kubectl apply -f k8s/01-kafka-nodepool.yaml
kubectl apply -f k8s/02-kafka-cluster.yaml
echo "Esperando a que el clúster Kafka esté listo..."
kubectl wait kafka/ticketera-kafka --for=condition=Ready --timeout=300s -n $NAMESPACE

echo "4. Creando tópicos de Kafka..."
kubectl apply -f k8s/03-kafka-topics.yaml

echo "5. Desplegando Apicurio Registry y Redis..."
kubectl apply -f k8s/04-apicurio-registry.yaml
kubectl apply -f k8s/05-redis.yaml

echo "6. Desplegando microservicios (si existen en 06-apps.yaml)..."
if [ -s k8s/06-apps.yaml ]; then
  kubectl apply -f k8s/06-apps.yaml
fi

echo "Infraestructura lista en el namespace '$NAMESPACE'."
kubectl get pods,kafkatopic -n $NAMESPACE
