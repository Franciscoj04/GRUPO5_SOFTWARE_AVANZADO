# Contratos de la Aplicación (Catálogo, Inventario, Órdenes) — guía para Plataforma y Operación

Variante del grupo: **estadio con asientos numerados + Saga orquestada** (orquestador en el módulo Órdenes).

Archivos fuente de verdad:
- gRPC: [`proto/ticketera.proto`](../proto/ticketera.proto)
- Eventos Avro: [`schemas/*.avsc`](../schemas/) (namespace `ticketera.events`)

---

## 1. API gRPC (`ticketera.TicketeraService`)

El comprador se identifica por el claim `sub` del JWT. **Pedido a Plataforma:** que el interceptor
deje `sub` en el contexto (`ctx` con la clave `comprador_id`) además de `correlation_id`.

| RPC | Módulo | Roles | Qué hace |
|---|---|---|---|
| `ListarEventos` | Catálogo | comprador, organizador-staff, administrador | Eventos con sus zonas y precios |
| `ObtenerDisponibilidad` | Inventario | comprador, organizador-staff, administrador | Resumen por zona y lista de asientos (filtrable) |
| `ReservarAsiento` | Inventario | comprador, administrador | Reserva un asiento 10 min; emite `ReservaCreada` |
| `CrearOrden` | Órdenes | comprador, administrador | Crea la orden sobre una reserva vigente y arranca la Saga |
| `ConsultarOrden` | Órdenes | comprador, organizador-staff, administrador | Estado de la orden (y QR cuando está completada) |

Montos siempre en **centavos** (`int64`); fechas en RFC 3339; IDs son UUID en texto.
El `correlation_id` viaja en la metadata gRPC (`correlation_id`) y se copia a los eventos.

### Códigos de error

| Situación | Código gRPC |
|---|---|
| Falta token / token inválido | `UNAUTHENTICATED` |
| Rol sin permiso | `PERMISSION_DENIED` |
| Campos obligatorios vacíos o UUID mal formado | `INVALID_ARGUMENT` |
| Evento, asiento, reserva u orden inexistente | `NOT_FOUND` |
| Asiento ya reservado/vendido (pierde la carrera) | `FAILED_PRECONDITION` |
| Reserva vencida o de otro comprador al crear la orden | `FAILED_PRECONDITION` / `PERMISSION_DENIED` |
| Deadline del cliente agotado | `DEADLINE_EXCEEDED` |

### Estados

- Asiento: `LIBRE → RESERVADO → VENDIDO` (y `RESERVADO → LIBRE` por expiración o compensación).
- Orden: `PENDIENTE_PAGO → PAGADA → COMPLETADA`, o `PENDIENTE_PAGO → CANCELADA`.

### Simulación de pagos (`CrearOrdenRequest.metodo_pago`)

`TARJETA_OK` (por defecto) · `TARJETA_RECHAZADA` · `FONDOS_INSUFICIENTES`.
Viaja en `OrdenCreada.metodo_pago`; **Pagos decide el resultado leyendo ese campo**.

---

## 2. Eventos de dominio (Avro + Schema Registry)

Reglas comunes:
- **Tópico = nombre del evento** (ya los crea `kafka-init`). **Subject** en Schema Registry: `<Tópico>-value`.
- Serialización **Avro, formato Confluent** (byte mágico 0 + schema id de 4 bytes + Avro binario). Los esquemas `schemas/*.avsc`
  se registran solos al arrancar el monolito (subject `<Tópico>-value`).
- **Header Kafka `correlation_id`** en todo mensaje; **`event_id`** (UUID) en el cuerpo: es la clave de idempotencia en Redis.
- Todos llevan `event_id`, `correlation_id`, `occurred_at` (timestamp-millis).
- Entrega **al menos una vez** (Outbox): todo consumidor debe ser idempotente por `event_id`.

| Evento | Productor | Consumidores | Clave Kafka | Campos propios |
|---|---|---|---|---|
| `ReservaCreada` | Inventario | Órdenes (trazabilidad), Operación (métricas/logs) | `asiento_id` | reserva_id, evento_id, asiento_id, comprador_id, expira_en |
| `OrdenCreada` | Órdenes | **Pagos** | `orden_id` | orden_id, reserva_id, evento_id, asiento_id, comprador_id, monto_centavos, moneda, metodo_pago |
| `PagoAprobado` | **Pagos** | Órdenes | `orden_id` | pago_id, orden_id, monto_centavos, moneda |
| `PagoRechazado` | **Pagos** | Órdenes | `orden_id` | pago_id, orden_id, motivo (enum), detalle? |
| `BoletoEmitido` | **Notificaciones** | Órdenes | `orden_id` | boleto_id, orden_id, evento_id, asiento_id, comprador_id, codigo_qr |
| `ReservaExpirada` | Inventario | Órdenes (cancela la orden si seguía pendiente) | `asiento_id` | reserva_id, evento_id, asiento_id, comprador_id |

`motivo` de `PagoRechazado`: `TARJETA_RECHAZADA`, `FONDOS_INSUFICIENTES`, `ERROR_TECNICO`.

### Qué debe hacer cada equipo

**Operación — Pagos**
1. Consumir `OrdenCreada` (idempotente por `event_id`).
2. Según `metodo_pago` publicar `PagoAprobado` o `PagoRechazado` (con `orden_id` y `correlation_id` copiados).
3. Guardar el pago en el esquema `payments` y el evento en el Outbox **en la misma transacción**.

**Operación — Notificaciones**
1. Consumir `PagoAprobado`. Con `orden_id` necesita evento/asiento/comprador: **los toma de `OrdenCreada`**
   (guardar en su esquema `notifications` una copia al consumirla; no leer tablas de otros módulos).
2. Generar `codigo_qr` y publicar `BoletoEmitido`.

**Plataforma** (ya resuelto por Aplicación; avisar si algo choca con su trabajo)
1. Codec Avro (`internal/platform/avro`), registro de esquemas al arrancar y `platform.outbox.payload` pasó de JSONB a
   BYTEA (guarda el mensaje ya serializado). Con un volumen viejo de Postgres hay que hacer `docker compose down -v`.
2. `sub` y roles ya llegan al contexto (`kernel.CompradorID(ctx)`, `kernel.Roles(ctx)`).
3. El publicador del Outbox usa `RequiredAcks=All` y partición por clave (antes perdía eventos con Kafka caído).

### Cómo producir y consumir eventos desde Pagos y Notificaciones

* **Producir:** guardar el evento con `events.Publicar(ctx, tx, evento)` dentro de la transacción del módulo. El evento es
  un struct con tags JSON iguales a los campos del `.avsc` que embebe `kernel.Metadata`. Se serializa a Avro y queda en el Outbox.
* **Consumir:** leer el tópico con `kafka-go`, decodificar con `avro.Codec.Decodificar(ctx, msg.Value)` (devuelve JSON) y
  usar el header `correlation_id`. Ejemplo completo: `internal/orders/adapters/kafka/consumer.go`.
* **Probar sin escribir código:** `tests/saga-simulada.sh`, o `docker exec ticketera-pub /bin/publicar-evento <Tópico> <clave> '<json>'`.

---

## 3. Flujo de la Saga (orquestada por Órdenes)

```
Comprador                Inventario            Órdenes (orquestador)        Pagos            Notificaciones
   | ReservarAsiento ------->|                         |                       |                   |
   |<------- reserva_id -----| --ReservaCreada-------->|                       |                   |
   | CrearOrden ------------------------------------->|                        |                   |
   |                         |<--valida reserva (puerto)|                       |                   |
   |<------- orden PENDIENTE_PAGO                      |--OrdenCreada--------->|                   |
   |                         |                         |<--PagoAprobado--------|--PagoAprobado---->|
   |                         |  confirma VENDIDO <-----| (orden PAGADA)        |                   |
   |                         |                         |<-----------------------------BoletoEmitido-|
   |                         |                         | (orden COMPLETADA)                        |
   Compensación: PagoRechazado -> Órdenes libera la reserva (puerto) -> asiento LIBRE -> orden CANCELADA
   Expiración:   reserva > 10 min -> Inventario libera y emite ReservaExpirada -> Órdenes cancela la orden pendiente
```

El diagrama formal con compensación irá en `docs/` (Fase F).
