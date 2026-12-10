# Pruebas del bloque Aplicación

Requisito: `docker compose up -d --build` corriendo en `Proyecto/fase1` (con volúmenes limpios: `docker compose down -v` antes).

| Prueba | Comando | Qué demuestra |
|---|---|---|
| Unitarias (dominio, casos de uso, Saga, codec Avro) | `docker build --target builder -t fase1-builder . && docker run --rm fase1-builder go test ./...` | Reglas de negocio sin infraestructura |
| **Concurrencia / cero sobreventa** | `./tests/concurrencia.sh` (`SOLICITUDES=500 ZONA_ID=VIP`) | N solicitudes simultáneas por el mismo asiento → exactamente 1 éxito |
| **Saga y eventos duplicados** | `./tests/saga-simulada.sh` | Camino feliz, compensación, duplicados, fuera de orden, expiración, pago tardío y contrato Avro |
| Publicar un evento a mano | `docker exec ticketera-pub /bin/publicar-evento PagoRechazado <orden_id> '{"pago_id":"p","orden_id":"<orden_id>","motivo":"FONDOS_INSUFICIENTES"}'` | Simula a Pagos (el contenedor `ticketera-pub` lo levanta `saga-simulada.sh`) |

Requisitos del enunciado cubiertos: *prueba de concurrencia sobre el mismo asiento* (`concurrencia.sh`),
*prueba de eventos duplicados* (`saga-simulada.sh`, escenario 3) y *flujo completo de compra con grpcurl*
(ver `docs/api-grpc.md`, al final).

Escenarios de troubleshooting probados a mano:

* **Kafka detenido con órdenes en curso:** `docker compose stop kafka`, crear una orden, `docker compose start kafka`.
  Los eventos quedan `PENDING` en `platform.outbox` y se publican al volver (`select topic,status from platform.outbox`).
* **Schema Registry detenido:** el monolito sigue operando con los esquemas ya registrados.
* **Ráfaga sobre el mismo asiento:** `./tests/concurrencia.sh`.
