# Referencia de los 5 contratos gRPC (`ticketera.TicketeraService`)

Fuente: [`proto/ticketera.proto`](../proto/ticketera.proto). Puerto `50051`, sin TLS (entorno local).
Todos los métodos exigen `authorization: Bearer <JWT de Keycloak>`; opcionalmente `correlation_id: <id>` en la metadata
(si falta, el servidor genera uno; viaja en los logs, en los eventos y en los headers de Kafka).

Convenciones: IDs en UUID (texto) · dinero en **centavos** (`int64`; grpcurl lo muestra como string) · fechas RFC 3339 ·
grpcurl omite los campos con valor cero (por eso a veces no aparece `reservados: 0`).

Obtener token y variables de ejemplo:

```bash
TOKEN=$(curl -s -d client_id=ticketera-client -d grant_type=password -d username=comprador1 -d password=1234 \
  http://localhost:8080/realms/ticketera/protocol/openid-connect/token | python -c "import sys,json;print(json.load(sys.stdin)['access_token'])")
EVENTO=11111111-1111-4111-8111-111111111111          # evento de demostración "Clásico Nacional"
grpcurl -plaintext -import-path proto -proto ticketera.proto -H "authorization: Bearer $TOKEN" -d '{}' \
  localhost:50051 ticketera.TicketeraService/ListarEventos
```

Roles (matriz en `internal/platform/auth/interceptor.go`):

| RPC | comprador | organizador-staff | administrador |
|---|:-:|:-:|:-:|
| ListarEventos | ✔ | ✔ | ✔ |
| ObtenerDisponibilidad | ✔ | ✔ | ✔ |
| ReservarAsiento | ✔ | ✘ | ✔ |
| CrearOrden | ✔ | ✘ | ✔ |
| ConsultarOrden | ✔ (solo suyas) | ✔ (todas) | ✔ (todas) |

---

## 1. `ListarEventos` — Catálogo

Lista los eventos con sus zonas y precios.

| Request | Tipo | Descripción |
|---|---|---|
| `incluir_cancelados` | bool | Por defecto solo `PROGRAMADO` |

Response `eventos[]`: `evento_id`, `nombre`, `descripcion`, `lugar`, `fecha`, `estado` (`PROGRAMADO`/`CANCELADO`),
`moneda`, `zonas[]` (`zona_id`, `nombre`, `precio_centavos`, `capacidad`).

```bash
grpcurl ... -d '{}' localhost:50051 ticketera.TicketeraService/ListarEventos
```
```json
{ "eventos": [ { "eventoId": "11111111-1111-4111-8111-111111111111", "nombre": "Clásico Nacional",
    "lugar": "Estadio Nacional", "fecha": "2027-03-20T20:00:00Z", "estado": "PROGRAMADO", "moneda": "GTQ",
    "zonas": [ { "zonaId": "VIP", "nombre": "Palco VIP", "precioCentavos": "25000", "capacidad": 20 },
               { "zonaId": "PLATEA", "precioCentavos": "12000", "capacidad": 100 },
               { "zonaId": "GENERAL", "precioCentavos": "5000", "capacidad": 300 } ] } ] }
```
Errores: `UNAUTHENTICATED` (sin token o inválido), `PERMISSION_DENIED` (rol sin permiso).

## 2. `ObtenerDisponibilidad` — Inventario

Resumen por zona y lista de asientos del evento.

| Request | Tipo | Descripción |
|---|---|---|
| `evento_id` | string | Obligatorio (UUID) |
| `zona_id` | string | Opcional: filtra por zona |
| `solo_libres` | bool | `true` → solo asientos `LIBRE` |

Response: `evento_id`, `resumen[]` (`zona_id`, `libres`, `reservados`, `vendidos`),
`asientos[]` (`asiento_id`, `zona_id`, `fila`, `numero`, `estado` = `LIBRE`/`RESERVADO`/`VENDIDO`).

```bash
grpcurl ... -d '{"evento_id":"'$EVENTO'","zona_id":"VIP","solo_libres":true}' localhost:50051 ticketera.TicketeraService/ObtenerDisponibilidad
```
```json
{ "eventoId": "11111111-...", "resumen": [ { "zonaId": "VIP", "libres": 19, "vendidos": 1 } ],
  "asientos": [ { "asientoId": "71c8f694-13ac-458d-a6ea-8560ca07eef5", "zonaId": "VIP", "fila": "A", "numero": 2, "estado": "LIBRE" } ] }
```
Errores: `INVALID_ARGUMENT` (UUID mal formado), `NOT_FOUND` (evento sin inventario).
Nota: una reserva vencida cuyo job aún no corrió (≤ 5 s) sigue apareciendo `RESERVADO`.

## 3. `ReservarAsiento` — Inventario

Reserva un asiento 10 minutos. Es la operación crítica contra sobreventa ([ADR 02](adr/ADR-02-sobreventa.md)).

| Request | Tipo | Descripción |
|---|---|---|
| `evento_id` | string | Obligatorio |
| `asiento_id` | string | Obligatorio |
| `idempotency_key` | string | Opcional: el mismo valor del mismo comprador devuelve la misma reserva sin duplicar |

El comprador es el claim `sub` del JWT (no se envía en el request).
Response: `reserva_id`, `evento_id`, `asiento_id`, `expira_en`. Publica `ReservaCreada`.

```json
{ "reservaId": "6e68334a-50ab-4a4f-97a7-a0e15320cfe7", "eventoId": "11111111-...",
  "asientoId": "cd8440cb-228a-4fe8-b296-0188e90d457b", "expiraEn": "2026-12-10T04:19:57Z" }
```
Errores: `FAILED_PRECONDITION` "el asiento ya no está disponible" (perdió la carrera o ya vendido) ·
`NOT_FOUND` "asiento no encontrado" · `INVALID_ARGUMENT` · `PERMISSION_DENIED` (`organizador-staff`).

## 4. `CrearOrden` — Órdenes

Crea la orden sobre una reserva **vigente y propia** y arranca la Saga ([ADR 03](adr/ADR-03-saga-orquestada.md)).
El monto sale del precio de la zona en Catálogo.

| Request | Tipo | Descripción |
|---|---|---|
| `reserva_id` | string | Obligatorio |
| `metodo_pago` | string | `TARJETA_OK` (por defecto), `TARJETA_RECHAZADA`, `FONDOS_INSUFICIENTES` (simulador de Pagos) |
| `idempotency_key` | string | Opcional |

Response `orden`: `orden_id`, `reserva_id`, `evento_id`, `asiento_id`, `comprador_id`, `estado`, `monto_centavos`,
`moneda`, `motivo_cancelacion`, `codigo_qr`, `creada_en`. Nace `PENDIENTE_PAGO` y publica `OrdenCreada`.

```json
{ "orden": { "ordenId": "fa4ae55f-5527-430b-8876-dc4f29ac5e7b", "reservaId": "6e68334a-...",
  "estado": "PENDIENTE_PAGO", "montoCentavos": "25000", "moneda": "GTQ", "creadaEn": "2026-12-10T04:09:57Z" } }
```
Errores: `NOT_FOUND` (reserva inexistente) · `PERMISSION_DENIED` "la reserva pertenece a otro comprador" ·
`FAILED_PRECONDITION` (reserva vencida/no activa, o la reserva ya tiene una orden) · `INVALID_ARGUMENT`
(UUID o `metodo_pago` inválido).

## 5. `ConsultarOrden` — Órdenes

Devuelve el estado actual de la orden. Es la forma de seguir la Saga: `PENDIENTE_PAGO → PAGADA → COMPLETADA`, o
`CANCELADA` (con `motivo_cancelacion`: `PAGO_RECHAZADO:<motivo>`, `RESERVA_EXPIRADA`, `RESERVA_PERDIDA_TRAS_PAGO`).
Cuando está `COMPLETADA`, incluye `codigo_qr` como Data URL PNG (`data:image/png;base64,...`) lista para usar como el
atributo `src` de una imagen.

| Request | Tipo | Descripción |
|---|---|---|
| `orden_id` | string | Obligatorio |

Un `comprador` solo ve sus órdenes; las ajenas responden `NOT_FOUND` (no se revela que existen).
`organizador-staff` y `administrador` ven cualquiera.

Errores: `NOT_FOUND` "orden no encontrada" · `INVALID_ARGUMENT`.

---

## Flujo completo de compra con grpcurl

```bash
# 1. elegir un asiento libre
ASIENTO=$(grpcurl ... -d '{"evento_id":"'$EVENTO'","zona_id":"GENERAL","solo_libres":true}' localhost:50051 \
  ticketera.TicketeraService/ObtenerDisponibilidad | python -c "import sys,json;print(json.load(sys.stdin)['asientos'][0]['asientoId'])")
# 2. reservar
RESERVA=$(grpcurl ... -d '{"evento_id":"'$EVENTO'","asiento_id":"'$ASIENTO'"}' localhost:50051 \
  ticketera.TicketeraService/ReservarAsiento | python -c "import sys,json;print(json.load(sys.stdin)['reservaId'])")
# 3. crear la orden (cambia metodo_pago a FONDOS_INSUFICIENTES para ver la compensación)
ORDEN=$(grpcurl ... -d '{"reserva_id":"'$RESERVA'","metodo_pago":"TARJETA_OK"}' localhost:50051 \
  ticketera.TicketeraService/CrearOrden | python -c "import sys,json;print(json.load(sys.stdin)['orden']['ordenId'])")
# 4. seguir la Saga hasta COMPLETADA (cuando Pagos y Notificaciones respondan)
grpcurl ... -d '{"orden_id":"'$ORDEN'"}' localhost:50051 ticketera.TicketeraService/ConsultarOrden
```
Pagos y Notificaciones ya consumen/publican sus eventos automáticamente. `tests/operacion.sh` recorre el flujo real;
`tests/saga-simulada.sh` queda para inyectar duplicados, desorden y fallos controlados.
