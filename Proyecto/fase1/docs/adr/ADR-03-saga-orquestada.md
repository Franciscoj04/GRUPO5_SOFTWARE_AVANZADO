# ADR 03 – Tipo de Saga: orquestada por el módulo Órdenes

* **Estado:** Aceptado
* **Fecha:** 2026-12
* **Responsable:** bloque Aplicación

## Contexto

La compra abarca varios módulos con datos separados (Inventario, Órdenes, Pagos, Notificaciones), así que no hay una
transacción ACID que los cubra. Hace falta una Saga con **compensación**: si el pago se rechaza, se libera el asiento.
La técnica sorteada para el grupo es **Saga orquestada**.

## Decisión

El módulo **Órdenes es el orquestador**. Mantiene el estado de la compra en `orders.ordenes` y decide el siguiente paso
según los eventos que recibe:

| Evento recibido | Acción del orquestador | Estado resultante |
|---|---|---|
| (comando) `CrearOrden` | Valida reserva, calcula monto, guarda orden + `OrdenCreada` | `PENDIENTE_PAGO` |
| `PagoAprobado` | Comando a Inventario: `ConfirmarReserva` | `PAGADA` |
| `BoletoEmitido` | Registra el código QR | `COMPLETADA` |
| `PagoRechazado` | **Compensación:** comando `LiberarReserva` | `CANCELADA` |
| `ReservaExpirada` | Cancela si seguía pendiente (Inventario ya liberó) | `CANCELADA` |

Detalles de diseño:

* **Comandos a Inventario** (confirmar/liberar) son llamadas a través del puerto `Reservas` (en el monolito son
  llamadas en proceso; en la Fase 2 se convertirán en gRPC sin cambiar la Saga). Son **idempotentes**.
* **Eventos** viajan por Kafka en Avro con el patrón Outbox: el cambio de estado y el evento se guardan en la misma
  transacción, así nunca hay "orden creada sin evento" ni al revés.
* **Idempotencia por estado:** cada manejador mira el estado actual de la orden y descarta lo ya aplicado. Reentregar
  un evento (Kafka es "al menos una vez") o vaciar Redis no cambia el resultado. La deduplicación con Redis queda
  como puerto opcional (`Deduplicador`) que aporta el bloque Operación.
* **Orden de ejecución seguro ante fallos:** primero el comando idempotente a Inventario, después la transición local.
  Si el proceso cae entre ambos, el mensaje no se confirma en Kafka, se reentrega y el segundo intento converge.
* **Offset confirmado después de procesar**; errores permanentes (orden inexistente, dato inválido) se descartan con log;
  los transitorios (BD caída) se reintentan sin límite con espera creciente.
* **Eventos fuera de orden:** `BoletoEmitido` y `PagoAprobado` están en tópicos distintos; si el boleto llega primero,
  el manejador devuelve un error reintentable y espera (hasta ~30 intentos). Un lector y una goroutine por tópico para
  que esa espera no bloquee a los demás.

## Opciones consideradas

| Opción | Motivo |
|---|---|
| **Orquestada (elegida)** | Es la técnica asignada. El flujo y las compensaciones están en un solo lugar, fáciles de leer, probar y depurar en vivo |
| Coreografiada | Cada módulo reacciona a eventos ajenos; el flujo queda disperso y es más difícil explicar qué pasa cuando algo falla |
| Transacción distribuida (2PC) | Incompatible con módulos extraíbles y con Kafka; bloqueante |

## Consecuencias

* (+) Un solo lugar (`orders/app/saga.go`) describe el flujo y su compensación; los estados son consultables
  (`ConsultarOrden`), lo que facilita el troubleshooting en vivo.
* (+) Pagos y Notificaciones solo necesitan consumir un evento y publicar otro; no conocen a Inventario.
* (−) El orquestador es un punto de coordinación: si cae, las compras en curso esperan (el estado persiste y se
  reanuda al volver, porque los eventos quedan en Kafka y en el Outbox).
* (−) Un pago aprobado tras perderse la reserva no se puede completar: se cancela la orden y se registra
  `REQUIERE REEMBOLSO`. El reembolso es trabajo de Pagos (fuera del alcance de la Fase 1).

## Evidencia

`tests/saga-simulada.sh` publica eventos Avro como lo harían Pagos y Notificaciones y comprueba: camino feliz con QR,
compensación (asiento vuelve a `LIBRE`), 5 duplicados con un solo efecto, `BoletoEmitido` antes de `PagoAprobado`,
reserva vencida que cancela la orden, pago tardío que no resucita la orden, y que el Schema Registry rechaza eventos
inválidos. Pruebas unitarias en `internal/orders/app/saga_test.go`.
