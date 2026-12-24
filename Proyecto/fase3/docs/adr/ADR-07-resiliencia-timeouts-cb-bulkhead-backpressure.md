# ADR-07: Estrategia de resiliencia (timeouts, reintentos, circuit breaker, bulkhead y backpressure)

- **Estado:** Aceptado
- **Fecha:** 2026-12-18
- **Responsables:** Integrante 2 (Operación) y Integrante 1 (Aplicación)

## Contexto

En la Fase 2 la Saga orquestada del Grupo 5 (estadio con asientos numerados) cruza límites de red por **gRPC** (monolito ↔ `inventory`) y **Kafka** (`orders` → `payments` → `orders`/`notifications`). Sin límites de tiempo ni aislamiento, una degradación en `inventory` o `payments` puede agotar goroutines, hilos JDBC o particiones de Kafka y tumbar el sistema completo durante la venta flash.

## Decisión

| Patrón | Componente | Valor implementado | Justificación |
|---|---|---|---|
| **Deadlines gRPC** | Monolito → `inventory` (`retry.go`, `inventory_grpc.go`, `client.go`) | Total: `3 s`; por intento: `900 ms` | Evita que peticiones colgadas saturen VUs y permite hasta 3 intentos dentro de los 3 s |
| **Reintentos seguros** | `retry.go` | Máx. `3` intentos **solo** si `idempotent=true` (`ReservarAsiento` exige `idempotency_key`); backoff `50 ms → 100 ms → 200 ms` (tope `250 ms`), jitter `×[0.75, 1.25]`; solo `Unavailable`, `DeadlineExceeded`, `ResourceExhausted` | Evita duplicar reservas no idempotentes y suaviza tormentas de reintentos (*thundering herd*) |
| **Circuit Breaker** | `breaker.go` (`inventory-public`, `inventory-saga`) | Umbral: `5` fallos de sistema consecutivos; enfriamiento: `10 s`; estado `half_open` con 1 sonda; errores de negocio (`FailedPrecondition`, `NotFound`, `AlreadyExists`) **no** abren el circuito | Protege contra cascadas de timeout sin dispararse porque los usuarios disputen el mismo asiento |
| **Bulkhead** | `breaker.go` | `inventory-public`: `64` en vuelo; `inventory-saga`: `32` en vuelo (rechazo inmediato `ResourceExhausted`) | Aísla el tráfico público de venta flash para que nunca bloquee `ConfirmarReserva` / `LiberarReserva` |
| **Backpressure Kafka (Pagos)** | `payments-service` (`application.yml`) | `concurrency: 4`, `max.poll.records: 20`, `ack-mode: manual_immediate`, Hikari pool `10`, Redis timeout `500 ms` | Acota el paralelismo por réplica y evita sobrecargar PostgreSQL o agotar memoria |
| **Reintentos Kafka (Pagos)** | `KafkaConfig.java` + `OrdenCreadaListener.java` | Errores permanentes → descarte + ack. Errores temporales → `ExponentialBackOff(200 ms, ×2, tope 2000 ms)` sin descartar mensaje | Garantiza entrega *at-least-once* ante caídas transitorias de BD o Schema Registry sin bloquear por poison pills |
| **Outbox confiabilidad** | `OutboxRelay.java` | Poll `200 ms`, lote `50`, `FOR UPDATE SKIP LOCKED`, `acks=all`, `enable.idempotence=true`, `delivery.timeout.ms: 10000` | Permite múltiples réplicas de Pagos sin duplicar trabajo ni perder eventos si Kafka cae |

### Comportamiento si Pagos falla o se vuelve lento

`Pagos` es asíncrono vía Kafka: el monolito no retiene conexiones HTTP/gRPC esperando el cobro. Si Pagos cae o aumenta latencia:
1. Los eventos `OrdenCreada` se acumulan en el tópico de Kafka (absorción de pico / *backpressure* natural).
2. Las órdenes permanecen en estado **`PENDIENTE_PAGO`**.
3. Al recuperarse Pagos, procesa el backlog con idempotencia doble (Redis `dedup:pagos-operacion:<event_id>` + `UNIQUE(event_id)`/`UNIQUE(orden_id)` en PostgreSQL).
4. Si una orden no recibe respuesta antes de expirar la reserva (`10 min`), `inventory` emite `ReservaExpirada` y la Saga cancela la orden y libera el asiento.

## Consecuencias

- `retry.go` no reintenta sobre `ErrCircuitOpen` ni `ErrBulkheadFull`, reduciendo presión cuando una dependencia falla.
- El uso de backoff sin tope de intentos en `payments` para errores transitorios protege la integridad financiera pero incrementa el consumer lag mientras la BD o Schema Registry estén caídos; Grafana alerta visualmente mediante `kafka_consumergroup_lag` y `payments_outbox_pending`.