# Contrato de integración (Grupo 5)

Namespace: `ticketera`. Órdenes: Go. Pagos: Java (Spring Boot).

## Services y métricas
| Servicio | Labels del Service | Puerto (nombre) | Ruta |
|---|---|---|---|
| ordenes | app=ordenes, observability=enabled | http (8081) | /metrics |
| inventario | app=inventario, observability=enabled | grpc (50051), http (8082) | /metrics |
| pagos | app=pagos, observability=enabled | http | /actuator/prometheus |

Métricas RED (los tres): `ticketera_requests_total`, `ticketera_request_errors_total`,
`ticketera_request_duration_seconds` (histograma). Etiquetas: `service`, `method`, `code`.
`service` = `ordenes` | `inventario` | `pagos`.

Negocio: `ticketera_ordenes_creadas_total{status}`, `ticketera_pagos_rechazados_total`.
En Pagos, `code` es `OK`, `DUPLICATE`, `REJECTED`, `INVALID` o `ERROR`; los tres últimos cuentan como error.
Nunca usar ids de usuario, orden o asiento como etiqueta.
Inventario también publica `ticketera_inventario_reservas_total{status}` (`reserved`, `rejected`, `error`).

## Logs (una línea JSON por evento, stdout)
`{"timestamp":"...","nivel":"INFO","servicio":"pagos","mensaje":"...","trace_id":"...","span_id":"..."}`

## gRPC: Órdenes -> Inventario
Archivo `proto/inventario.proto` (`inventario.v1.InventarioService/ReservarAsiento`).
Sin TLS. Al desplegarlo, poner `INVENTARIO_GRPC_ADDR=inventario:50051` en `ordenes-config`.
`reservado=false` se traduce en HTTP 409. El contexto `traceparent` llega en la metadata
(Inventario debe usar el interceptor/stats handler de OpenTelemetry en el servidor).

## Kafka: Órdenes -> Pagos
- Tópico `ordenes.creadas`, clave = ordenId, consumer group `pagos`.
- Valor: Avro `schemas/OrdenCreada.avsc` con byte 0 + schema id (4 bytes), igual que Práctica 3.
- Headers: `traceparent` y `tracestate` (W3C). Pagos debe **extraerlos** y crear su span hijo.

## Variables comunes
`OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector.observability:4317` (gRPC),
`FAULT_ENABLED`, `FAULT_LATENCY_MS`, `FAULT_ERROR_RATE` (0 a 1).
