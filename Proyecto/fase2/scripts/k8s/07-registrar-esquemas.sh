#!/usr/bin/env bash
# Registra los .avsc de Fase 1 (sin cambios) en el Schema Registry del clúster. Subject = <Topic>-value.
set -euo pipefail
PY=$(command -v python3 || command -v python)
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
kubectl -n plataforma port-forward svc/schema-registry 18081:8081 >/dev/null & PF=$!
trap 'kill $PF 2>/dev/null || true' EXIT
sleep 3
for f in "$ROOT"/monolito/schemas/*.avsc; do
  topic=$(basename "$f" .avsc)
  body=$("$PY" -c 'import json,sys; print(json.dumps({"schema": open(sys.argv[1]).read()}))' "$f")
  printf '%s -> ' "$topic"
  curl -s -X POST -H 'Content-Type: application/vnd.schemaregistry.v1+json' --data "$body" \
    "http://localhost:18081/subjects/${topic}-value/versions"; echo
done
curl -s http://localhost:18081/subjects; echo
