# Evidencias de troubleshooting

Fecha de ejecución: **11 de diciembre de 2026**  
Entorno: Docker Compose, monolito Go, PostgreSQL, Kafka KRaft, Schema Registry, Redis y Keycloak.

> En esta máquina PostgreSQL se publicó temporalmente en `55433` porque el puerto `5433` ya estaba ocupado. En el
> entorno de entrega se puede ejecutar con el puerto definido en `.env.example`.

## 1. Kafka detenido y recuperación del Outbox

Se detuvo Kafka antes de crear una reserva y una orden:

```bash
POSTGRES_PORT=55433 docker compose stop kafka
```

La compra se creó con el `correlation_id` `evidencia-kafka-001`. Mientras Kafka estaba detenido, el Outbox mostró:

```text
    topic     | status
--------------+---------
 ReservaCreada | PENDING
 OrdenCreada   | PENDING
(2 rows)
```

Después se reactivó Kafka:

```bash
POSTGRES_PORT=55433 docker compose start kafka
```

El mismo Outbox pasó a estado `SENT` y la orden terminó correctamente:

```text
    topic     | status
--------------+--------
 ReservaCreada | SENT
 OrdenCreada   | SENT

                  id                  |   estado
--------------------------------------+------------
 3d0426fd-d65f-4383-bcff-8b57f5050f23 | COMPLETADA
```

Los logs demostraron que el identificador sobrevivió al reinicio y recorrió Kafka:

```text
"msg":"Evento publicado desde Outbox","topic":"OrdenCreada","correlation_id":"evidencia-kafka-001"
"msg":"evento Kafka procesado","topic":"OrdenCreada","grupo":"pagos-operacion","correlation_id":"evidencia-kafka-001"
"msg":"Evento publicado desde Outbox","topic":"PagoAprobado","correlation_id":"evidencia-kafka-001"
"msg":"evento Kafka procesado","topic":"PagoAprobado","grupo":"notificaciones-operacion-pagos","correlation_id":"evidencia-kafka-001"
"msg":"Evento publicado desde Outbox","topic":"BoletoEmitido","correlation_id":"evidencia-kafka-001"
```

**Resultado:** Kafka puede detenerse sin perder la orden; los eventos quedan pendientes y se procesan al volver el servicio.

## 2. Redis vacío

Se vació Redis y se verificó que no quedaran claves:

```text
FLUSHDB:
OK
DBSIZE:
0
```

Luego se ejecutó la prueba real del bloque Operación:

```bash
POSTGRES_PORT=55433 ./tests/operacion.sh
```

Resultado relevante:

```text
OK compra exitosa con PagoAprobado y BoletoEmitido
OK pago rechazado con compensación de Inventario
OK pago aprobado tardío no genera boleto para orden cancelada
OK Redis vacío y eventos duplicados sin boleto adicional
OPERACION OK
```

**Resultado:** al perderse las claves de Redis, las restricciones únicas y el estado persistido en PostgreSQL evitan pagos o boletos duplicados.

## 3. Cambio de roles en Keycloak

Se retiró temporalmente el rol `comprador` al usuario `comprador1`. El mismo token pudo autenticarse, pero no tuvo autorización:

```text
ERROR:
  Code: PermissionDenied
  Message: rol sin permiso para este endpoint
exit_code=71
```

También se probó un token inválido:

```text
ERROR:
  Code: Unauthenticated
  Message: token inválido o expirado
exit_code=80
```

Finalmente se restauró el rol `comprador` y el usuario volvió a consultar el catálogo:

```text
eventos=1
```

**Resultado:** el sistema diferencia correctamente autenticación (`UNAUTHENTICATED`) de autorización (`PERMISSION_DENIED`).

## 4. Health check gRPC

Comando:

```bash
docker run --rm --add-host=host.docker.internal:host-gateway \
  -v "$(pwd)/proto:/p" fullstorydev/grpcurl \
  -plaintext -import-path /p -proto health.proto -d '{"service":""}' \
  host.docker.internal:50051 grpc.health.v1.Health/Check
```

Resultado:

```json
{
  "status": "SERVING"
}
```

El contrato usado para consultar el health check está en [`../proto/health.proto`](../proto/health.proto).

## 5. Ráfaga de 200 solicitudes

```bash
POSTGRES_PORT=55433 SOLICITUDES=200 ./tests/concurrencia.sh
```

Resultado:

```text
Resultado en 64ms (p50=48ms p95=61ms):
  FailedPrecondition   199
  OK                   1
Libres después: 298 (antes 299) | estado del asiento: RESERVADO

OK: 1 éxito y 199 rechazos. Sin sobreventa.
```

**Conclusión:** los escenarios de troubleshooting solicitados por el enunciado fueron ejecutados y documentados.

## 6. Registro completo de pruebas de uso

El registro crudo de la ejecución desde una instalación limpia está disponible en
[`pruebasDeUso.txt`](./pruebasDeUso.txt). Incluye los comandos y salidas de:

* reconstrucción del entorno con Docker Compose;
* pruebas unitarias y health check gRPC;
* compra real con pago aprobado, rechazo y compensación;
* prueba de concurrencia con 200 solicitudes;
* escenarios de Saga e idempotencia;
* decodificación y validación del boleto como PNG de 256×256.
