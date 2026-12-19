# ADR-09 — Kafka con Strimzi 1.4 (KRaft, Kafka 4.3.0, API kafka.strimzi.io/v1), factor de replicación y topología del clúster

**Estado:** propuesto (Plataforma) · **Fase 2**

## Contexto
La Fase 1 usaba un solo broker Kafka con RF=1. La Fase 2 exige Kafka con Strimzi en KRaft, tópicos como `KafkaTopic`
y que el sistema siga vendiendo al drenar un nodo o detener un broker. El clúster tiene 1 control plane y 2 workers.

## Decisión
- `KafkaNodePool` `dual` con 3 réplicas (roles controller+broker), sin ZooKeeper.
- Todos los tópicos: **RF=3, `min.insync.replicas=2`, 6 particiones**. Productores con `acks=all` e idempotencia (ya así en payments/outbox).
- Antiafinidad **preferida** (no requerida) entre brokers: con 2 workers quedan 2+1; si un worker cae siguen 2 de 3 (quórum KRaft y ISR=2 se mantienen).
- Memoria limitada: 1Gi request / 1.5Gi limit por broker, heap 512–768 MiB.
- Schema Registry Confluent (mismo formato que usan monolito/inventory/payments) con `_schemas` RF=3; subjects `<Topic>-value` con los `.avsc` de Fase 1 sin cambios.

## Justificación
RF=2 con minISR=2 bloquearía escrituras al perder un broker; RF=1 perdería eventos. RF=3/minISR=2 es el mínimo que tolera 1 fallo sin perder datos
ni disponibilidad de escritura. 6 particiones permiten 2 réplicas de payments × concurrency 4 sin consumidores ociosos.

## Consecuencias
- Cada broker consume ~1.5 GiB: los workers necesitan ≥ 6–8 GiB de RAM en total con Jenkins y Prometheus.
- Si solo hay 1 worker disponible, la antiafinidad preferida permite 3 brokers en el mismo nodo (sin tolerancia a la caída del nodo): es una limitación aceptada de laboratorio.
- Alta disponibilidad del plano de control: fuera de alcance (punto extra).
