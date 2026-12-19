# ADR-10 — Outbox publicado por lotes (monolito e Inventario)

**Estado:** aceptado · **Fase 2** · Detectado en la venta flash por Plataforma, revisado con Aplicación.

## Contexto
El worker del Outbox (`internal/platform/outbox`) leía hasta 50 filas `PENDING` cada 2 s y las publicaba **de una en una**
con `WriteMessages`. `kafka-go` espera por defecto `BatchTimeout = 1 s` antes de enviar un lote, así que cada mensaje costaba ~1 s:
**≈ 1 evento/s**. En la venta flash (≈ 1,000 órdenes en segundos) la cola tardaba más de 10 minutos, el pago llegaba después de que la
reserva (TTL 10 min) expirara y el inventario quedaba sin ventas confirmadas (los asientos reservados volvían a `LIBRE`).

## Decisión
- Leer hasta 200 pendientes, publicarlos en **una sola llamada** `WriteMessages` (`RequiredAcks=All`, `BatchTimeout=10 ms`, `BatchSize=200`).
- Marcar `SENT` **solo después** de que el broker confirme el lote; si falla Kafka, nada se marca y el lote completo se reintenta (al-menos-una-vez, igual que antes).
- Intervalo de sondeo de 2 s a 250 ms. El liderazgo por advisory lock y el orden por `created_at` no cambian.

## Consecuencias
- Rendimiento medido: el backlog de 4,200 eventos se vació en < 1 min; la venta flash completa las compras (937 vendidos en la corrida oficial).
- Los consumidores ya eran idempotentes (dedup Redis + manejadores por estado), así que una republicación tras un fallo parcial es inocua.
- Contratos Avro/Protobuf sin cambios. El mismo cambio se aplicó a Inventario (código idéntico).
- Deuda conocida (Aplicación): el consumidor `BoletoEmitido` de la Saga reintenta hasta 30 veces (~2.5 min) un evento "fuera de orden" bloqueando su partición; un backlog viejo se ve como lag fijo. `scripts/calificacion/limpiar-saga.sh` lo limpia entre ensayos.
