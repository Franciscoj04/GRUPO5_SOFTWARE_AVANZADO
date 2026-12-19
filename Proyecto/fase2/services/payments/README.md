# payments-service (Fase 2) — Java 21 + Spring Boot 3.3.5

Servicio de **Pagos** extraído del monolito. Asíncrono: consume `OrdenCreada` (grupo `pagos-operacion`),
simula el cobro y publica `PagoAprobado` / `PagoRechazado` por Outbox. No tiene RPCs de negocio.

| Puerto | Uso |
|---|---|
| 8081 | `/metrics` (Prometheus), `/healthz` (liveness), `/readyz` (readiness: BD) |
| 50054 | gRPC Health Check (`""` y `ticketera.PaymentsService`) |

## Variables de entorno
`DB_URL`, `DB_USER`, `DB_PASSWORD`, `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`, `KAFKA_BROKERS`,
`SCHEMA_REGISTRY_URL`, `KAFKA_CONCURRENCY` (4), `DB_POOL_SIZE` (10). Sin secretos en el repo: van en Secrets de K8s.

## Construir y probar
    docker build -t payments-service:dev .                  # compila Y corre las pruebas unitarias
    docker build --build-arg SKIP_TESTS=true -t payments-service:dev .   # sin pruebas (solo emergencia)
    mvn test                                                 # si tienes Maven local

## Contratos
- Esquemas Avro: `src/main/resources/schemas/*.avsc` = copia exacta de Fase 1. Formato Confluent (`0x00` + schemaId 4 B),
  subject `<Tópico>-value`, tópicos `OrdenCreada`, `PagoAprobado`, `PagoRechazado`; clave de partición = `orden_id`.
- BD propia: `src/main/resources/db/001_schema.sql` (se aplica al arrancar; también sirve como migración manual).
- Migración desde Fase 1: `scripts/migrate_fase1.sh`.

## Idempotencia y resiliencia
1. Redis `dedup:pagos-operacion:<event_id>` (lease 120 s → `done` 24 h; fail-open si Redis cae).
2. PostgreSQL: `SELECT ... FOR UPDATE` por orden + `UNIQUE(event_id)`, `UNIQUE(orden_id)` + `ON CONFLICT DO NOTHING`.
3. Pago + evento en la **misma transacción** (Outbox). `OutboxRelay` cada 200 ms, `FOR UPDATE SKIP LOCKED`, `acks=all`, idempotencia.
4. Backpressure: `concurrency=4`, `max.poll.records=20`, ack manual inmediato.
5. Errores permanentes (datos inválidos, mensaje corrupto) → descarte + ack. Temporales → backoff 200 ms ×2 (máx 2 s), sin perder el mensaje.
