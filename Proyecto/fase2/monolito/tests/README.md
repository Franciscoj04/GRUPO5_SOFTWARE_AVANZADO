# Pruebas de Fase 2 e integración remota

Requisito: `docker compose up -d --build` corriendo en `Proyecto/fase2/monolito`.
La primera ejecución migra los datos de Inventario a su base propia; las siguientes omiten esa
migración mediante el registro persistente. Para repetir desde cero, respalda los datos, detén el
stack, elimina únicamente el volumen `inventory_postgres_data`, elimina el contenedor finalizado
`inventory-migrate` y vuelve a levantar Compose.

| Prueba | Comando | Qué demuestra |
|---|---|---|
| Unitarias (dominio, casos de uso, Saga, codec Avro) | `docker build --target builder -t ticketera-fase2-builder . && docker run --rm ticketera-fase2-builder go test ./...` | Reglas de negocio sin infraestructura |
| **Concurrencia / cero sobreventa** | `./tests/concurrencia.sh` (`SOLICITUDES=500 ZONA_ID=VIP`) | N solicitudes simultáneas por el mismo asiento → exactamente 1 éxito |
| **Compra real con Pagos/Notificaciones/Inventario** | `./tests/operacion.sh` | Pago aprobado, rechazo con compensación remota, boleto QR, duplicados y expiración |
| **Saga y eventos duplicados** | `./tests/saga-simulada.sh` | Inyección controlada de eventos repetidos/fuera de orden y contrato Avro |
| Publicar un evento a mano | `docker exec ticketera-pub /bin/publicar-evento PagoRechazado <orden_id> '{"pago_id":"p","orden_id":"<orden_id>","motivo":"FONDOS_INSUFICIENTES"}'` | Inyección de un evento para troubleshooting |
| Registro completo de ejecución | [docs/pruebasDeUso.txt](../docs/pruebasDeUso.txt) | Evidencia cruda de una ejecución limpia, incluyendo QR PNG 256×256 |

`saga-simulada.sh` crea fixtures persistidas sin publicar `OrdenCreada`, para que los consumidores reales de Pagos y
Notificaciones no compitan con los eventos que el script inyecta. El flujo real de esos consumidores, incluido el QR
PNG, se valida en `operacion.sh`.

Requisitos del enunciado cubiertos: *prueba de concurrencia sobre el mismo asiento* (`concurrencia.sh`),
*prueba de eventos duplicados* (`saga-simulada.sh` y `operacion.sh`) y *flujo completo de compra con grpcurl*
(ver `docs/api-grpc.md`, al final).

Escenarios de troubleshooting probados a mano:

* **Kafka detenido con órdenes en curso:** `docker compose stop kafka`, crear una orden, `docker compose start kafka`.
  Los eventos quedan `PENDING` en `platform.outbox` y se publican al volver (`select topic,status from platform.outbox`).
* **Schema Registry detenido:** el monolito sigue operando con los esquemas ya registrados.
* **Ráfaga sobre el mismo asiento:** `./tests/concurrencia.sh`.
* **Redis vacío:** `docker compose exec redis redis-cli FLUSHDB` y luego `./tests/operacion.sh`; las claves únicas de
  pagos y boletos mantienen el resultado idempotente.
