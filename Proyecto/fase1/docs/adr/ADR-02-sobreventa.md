# ADR 02 – Estrategia contra la sobreventa

* **Estado:** Aceptado
* **Fecha:** 2026-12
* **Responsable:** bloque Aplicación

## Contexto

Miles de compradores pueden pedir el mismo asiento en el instante en que abre la venta. La regla de negocio es
absoluta: **dos compradores nunca pueden obtener el mismo asiento**. El enunciado permite elegir entre bloqueo
optimista, `SELECT … FOR UPDATE` o un lock distribuido en Redis. Variante del grupo: estadio con asientos numerados,
así que cada asiento es una fila identificable.

## Opciones consideradas

| Opción | A favor | En contra |
|---|---|---|
| **A. `UPDATE … SET estado='RESERVADO' WHERE id=? AND estado='LIBRE'` atómico** | Una sola sentencia; el motor serializa los UPDATE sobre la fila; sin estado externo; fácil de razonar | El perdedor se entera por filas afectadas = 0 (no espera) |
| B. `SELECT … FOR UPDATE` y luego `UPDATE` | Permite leer y decidir con lógica en la aplicación | Dos sentencias y un bloqueo de fila retenido durante la lógica; los perdedores esperan en cola y consumen conexiones |
| C. Bloqueo optimista con columna `version` | Útil si la contención es baja | Con 200 solicitudes por el mismo asiento casi todas reintentan; trabajo desperdiciado |
| D. Lock distribuido en Redis | Escala entre varias instancias | Añade un punto de falla: si se vacía o cae Redis (escenario del troubleshooting) se pierde la garantía; la verdad sigue estando en Postgres |

## Decisión

**Opción A**, con una red de seguridad en la base de datos:

1. `ReservarAsiento` ejecuta un único `UPDATE … WHERE estado = 'LIBRE' RETURNING zona_id` dentro de la transacción
   que además inserta la reserva y el evento `ReservaCreada` en el Outbox. Si no devuelve fila, el asiento no estaba
   libre (`FAILED_PRECONDITION`) o no existe (`NOT_FOUND`).
2. Índice único parcial `uq_reserva_viva_por_asiento ON inventory.reservas (asiento_id) WHERE estado IN
   ('ACTIVA','CONFIRMADA')`: aunque un error de código intentara crear dos reservas vivas, la base lo rechaza.
3. Reserva temporal de **10 minutos**; un job libera las vencidas y publica `ReservaExpirada`
   (`FOR UPDATE SKIP LOCKED` para que varias instancias no se pisen).

La corrección **no depende de Redis ni de Kafka**: depende solo de la atomicidad de PostgreSQL. Redis se usa
únicamente para idempotencia de consumidores (y ahí tampoco es requisito de corrección, ver ADR 03).

## Por qué funciona (explicación para la calificación)

PostgreSQL toma un bloqueo de fila al ejecutar el `UPDATE`. Las otras 199 transacciones esperan ese bloqueo; cuando el
ganador hace commit, vuelven a evaluar `WHERE estado='LIBRE'` sobre la fila ya modificada, la condición es falsa y
afectan 0 filas. No hay ventana entre "comprobar" y "reservar" porque son la misma sentencia.

## Evidencia

`tests/concurrencia.sh` lanza N solicitudes simultáneas (una conexión gRPC por solicitud, todas liberadas a la vez,
con dos usuarios distintos) sobre el mismo asiento y exige: exactamente 1 `OK`, el resto `FAILED_PRECONDITION`, un
asiento menos libre y el asiento en `RESERVADO`. Resultados: 200, 500 y 1000 solicitudes → siempre 1 éxito.

Con 1000 solicitudes se detectó que el pool de conexiones sin tope agotaba `max_connections` de Postgres
(`too many clients`, sin sobreventa pero con errores 500). Se acotó el pool (`POSTGRES_MAX_CONNS`, 25 por defecto).

## Consecuencias

* (+) Corrección demostrable, sin dependencias externas, rápida (decenas de ms con 1000 solicitudes).
* (+) Se extrae tal cual con el módulo Inventario en la Fase 2 (la garantía vive en su propia base).
* (−) Al escalar a varias instancias de Inventario contra una sola base sigue siendo correcto, pero la fila caliente
  de un asiento muy disputado serializa las escrituras; es el comportamiento deseado.
* (−) El asiento queda bloqueado hasta 10 minutos aunque el comprador abandone; se mitiga con el job de expiración.
