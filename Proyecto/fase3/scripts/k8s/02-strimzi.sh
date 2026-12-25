#!/usr/bin/env bash
# Operador Strimzi + clúster Kafka KRaft (KafkaNodePool) + KafkaTopic declarativos.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
helm repo add strimzi https://strimzi.io/charts/ >/dev/null
helm upgrade --install strimzi strimzi/strimzi-kafka-operator --version 1.4.0 -n datos \
  --set watchNamespaces={datos} --set resources.limits.memory=384Mi --set resources.requests.memory=256Mi --wait
kubectl apply -f "$ROOT/k8s/strimzi/kafka.yaml"
kubectl -n datos wait kafka/ticketera --for=condition=Ready --timeout=600s
kubectl -n datos get kafkatopic
