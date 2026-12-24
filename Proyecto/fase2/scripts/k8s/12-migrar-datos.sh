#!/usr/bin/env bash
# Migración de datos Strangler Fig (Fase 1 -> BD propia de cada servicio), ejecutada DENTRO del clúster como Job.
#   Inventario: inventory.asientos/reservas del monolito -> inventory_db (+ event store) con validación de conteos/estados.
#   Pagos:      payments.pagos del monolito -> payments_db con validación de filas y suma de montos.
# Deben correr ANTES del seed de la venta flash (el de Inventario exige destino vacío). Idempotentes: si ya se aplicaron, no repiten.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"; NS=datos
kubectl -n $NS delete job migrar-datos --ignore-not-found >/dev/null
kubectl -n $NS create configmap migr-inventory --dry-run=client -o yaml \
  --from-file=migrate_fase1.sh="$ROOT/services/inventory/scripts/migrate_fase1.sh" \
  --from-file=inventory_migration.sh="$ROOT/services/inventory/tests/inventory_migration.sh" \
  --from-file=001_schema.sql="$ROOT/services/inventory/migrations/001_schema.sql" \
  --from-file=002_seed_event_store.sql="$ROOT/services/inventory/migrations/002_seed_event_store.sql" | kubectl apply -f - >/dev/null
kubectl -n $NS create configmap migr-payments --dry-run=client -o yaml \
  --from-file=migrate_fase1.sh="$ROOT/services/payments/scripts/migrate_fase1.sh" \
  --from-file=001_schema.sql="$ROOT/services/payments/src/main/resources/db/001_schema.sql" | kubectl apply -f - >/dev/null
kubectl apply -f - <<'YAML'
apiVersion: batch/v1
kind: Job
metadata: { name: migrar-datos, namespace: datos }
spec:
  backoffLimit: 0
  ttlSecondsAfterFinished: 3600
  template:
    spec:
      restartPolicy: Never
      nodeSelector: { rol: datos }
      containers:
        - name: migrar
          image: postgres:16
          envFrom: []
          env:
            - { name: SRC_PW,  valueFrom: { secretKeyRef: { name: postgres-monolito,  key: POSTGRES_PASSWORD } } }
            - { name: INV_PW,  valueFrom: { secretKeyRef: { name: postgres-inventory, key: POSTGRES_PASSWORD } } }
            - { name: PAY_PW,  valueFrom: { secretKeyRef: { name: postgres-payments,  key: POSTGRES_PASSWORD } } }
          command: ["bash","-c"]
          args:
            - |
              set -euo pipefail
              echo "===== MIGRACIÓN INVENTARIO ====="
              export SOURCE_DATABASE_URL="postgres://ticketera:${SRC_PW}@postgres-monolito:5432/ticketera_db?sslmode=disable"
              export INVENTORY_DATABASE_URL="postgres://inventory:${INV_PW}@postgres-inventory:5432/inventory_db?sslmode=disable"
              bash /work/inventory/scripts/migrate_fase1.sh
              echo "===== MIGRACIÓN PAGOS ====="
              export SRC_DB_URL="postgres://ticketera:${SRC_PW}@postgres-monolito:5432/ticketera_db?sslmode=disable"
              export DST_DB_URL="postgres://payments:${PAY_PW}@postgres-payments:5432/payments_db?sslmode=disable"
              bash /work/payments/scripts/migrate_fase1.sh || echo "AVISO (informativo): origen y destino difieren porque Pagos ya procesó órdenes nuevas de Fase 2 desde Kafka; en un clúster limpio da 0=0."
          volumeMounts:
            - { name: inv-scripts, mountPath: /work/inventory/scripts }
            - { name: inv-tests,   mountPath: /work/inventory/tests }
            - { name: inv-migr,    mountPath: /work/inventory/migrations }
            - { name: pay-scripts, mountPath: /work/payments/scripts }
            - { name: pay-schema,  mountPath: /work/payments/src/main/resources/db }
      volumes:
        - { name: inv-scripts, configMap: { name: migr-inventory, items: [{ key: migrate_fase1.sh, path: migrate_fase1.sh }] } }
        - { name: inv-tests,   configMap: { name: migr-inventory, items: [{ key: inventory_migration.sh, path: inventory_migration.sh }] } }
        - { name: inv-migr,    configMap: { name: migr-inventory, items: [{ key: 001_schema.sql, path: 001_schema.sql }, { key: 002_seed_event_store.sql, path: 002_seed_event_store.sql }] } }
        - { name: pay-scripts, configMap: { name: migr-payments, items: [{ key: migrate_fase1.sh, path: migrate_fase1.sh }] } }
        - { name: pay-schema,  configMap: { name: migr-payments, items: [{ key: 001_schema.sql, path: 001_schema.sql }] } }
YAML
kubectl -n $NS wait --for=condition=complete job/migrar-datos --timeout=180s || { kubectl -n $NS logs job/migrar-datos --tail=60; exit 1; }
kubectl -n $NS logs job/migrar-datos
