# Bloque Operación: Pagos, Notificaciones, Idempotencia y Observabilidad

Este documento corresponde al **integrante 3** de la distribución de Fase 1. La variante usada por el grupo es
estadio con asientos numerados y Saga orquestada por Órdenes.

## Alcance implementado

| Requisito | Implementación |
|---|---|
| O01–O05 | `internal/payments`: estados `APROBADO`/`RECHAZADO`, cobro simulado y eventos `PagoAprobado`/`PagoRechazado` |
| O06 | `orders/adapters/kafka` recibe los eventos y coordina la confirmación o compensación de Inventario |
| O07–O11 | `internal/notifications`: snapshot local de `OrdenCreada`, boleto, código QR determinista e idempotencia por orden |
| O12–O13 | `internal/platform/idempotency` usa Redis con `SET NX EX`; las tablas con claves únicas son segunda barrera |
| O14–O16 | `slog.NewJSONHandler`, `correlation_id` en metadata gRPC y header Kafka/Outbox |
| O17 | Health check estándar `grpc.health.v1.Health` sin autenticación |
| O18 | `tests/concurrencia.sh`: 200 o más solicitudes sobre el mismo asiento |
| O19–O20 | `tests/saga-simulada.sh` y `tests/operacion.sh`, además de los scripts de grpcurl documentados |
| O21–O25 | Flujos exitoso/rechazado y troubleshooting de Kafka, Redis y Keycloak documentados abajo |

## Flujo de Operación

1. Órdenes guarda `OrdenCreada` en el Outbox dentro de su transacción.
2. Pagos consume el evento, decide el resultado según `metodo_pago` y guarda el pago más `PagoAprobado` o
   `PagoRechazado` en una única transacción.
3. Notificaciones consume `OrdenCreada` y mantiene una copia en `notifications.ordenes_contexto`; luego consume
   `PagoAprobado`, genera el código QR y guarda el boleto más `BoletoEmitido` en una única transacción.
4. Órdenes consume los eventos resultantes. Si el pago se rechaza, libera la reserva y cancela la orden.

Los módulos no leen las tablas de otros módulos. La información que Notificaciones necesita para emitir el boleto
viaja en `OrdenCreada` y queda en su propio esquema.

## Idempotencia

Cada consumidor tiene un grupo Kafka y un prefijo Redis independiente. El evento se reclama con `SET NX EX`; al
finalizar se marca como `done`. Si el proceso muere, la marca `processing` expira y Kafka vuelve a entregar el mensaje.

Redis no es la única garantía: `payments.pagos.orden_id` y `notifications.boletos.orden_id` son únicos, y los casos de
uso consultan esas tablas antes de publicar. Por eso vaciar Redis no duplica pagos ni boletos.

## Código QR

El campo `codigo_qr` ahora contiene una imagen PNG como Data URL:
`data:image/png;base64,<imagen>`. La imagen codifica el texto `TKT1.<payload>.<firma>`, cuya carga JSON está codificada
en Base64 URL-safe y cuya firma es HMAC-SHA256 con `QR_SIGNING_SECRET`. Es determinista para la orden, asiento, evento
y comprador: reentregar `PagoAprobado` devuelve la misma imagen en vez de crear otro boleto.

La Data URL se puede mostrar directamente en un cliente web con `<img src="codigo_qr">` o decodificar para guardar un
archivo PNG.

## Troubleshooting

### Kafka detenido

```bash
docker compose stop kafka
# crear una orden mientras Kafka está detenido
docker compose exec -T postgres psql -U ticketera -d ticketera_db \
  -c "select topic,status from platform.outbox order by created_at desc limit 10;"
docker compose start kafka
```

Los eventos quedan `PENDING`; el worker del Outbox y los consumidores se reconectan y los procesan al volver Kafka.

### Redis vacío

```bash
docker compose exec redis redis-cli FLUSHDB
./tests/operacion.sh
```

El sistema vuelve a procesar la entrega, pero las claves únicas y la consulta previa en cada módulo impiden efectos
duplicados. Los logs muestran que la deduplicación persistente tomó el relevo.

### Keycloak modificado

```bash
docker compose logs monolito | rg 'token|rol|Keycloak|OIDC'
curl -s http://localhost:8080/realms/ticketera/.well-known/openid-configuration
```

Un token sin el rol permitido responde `PERMISSION_DENIED`; un token inválido responde `UNAUTHENTICATED`. El health
check gRPC continúa disponible para distinguir autenticación de disponibilidad del monolito.

### Consultas útiles

```bash
docker compose exec -T postgres psql -U ticketera -d ticketera_db \
  -c "select orden_id,estado,motivo from payments.pagos order by creado_en desc limit 10;"
docker compose exec -T postgres psql -U ticketera -d ticketera_db \
  -c "select orden_id,codigo_qr from notifications.boletos order by emitido_en desc limit 10;"
docker compose exec redis redis-cli --scan --pattern 'idempotency:*'
```
