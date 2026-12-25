# SLOs y presupuesto de error

Reglas: [`k8s/observabilidad/reglas-slo.yaml`](../k8s/observabilidad/reglas-slo.yaml). Panel: Grafana, `ticketera-f3-operacion`.

| | Compra | Reserva |
|---|---|---|
| Qué mide | `ReservarAsiento` y `CrearOrden` que no fallan por culpa del sistema | `ReservarAsiento` respondido en 500 ms o menos |
| Objetivo | 99 % en 7 días | 95 % en 7 días (equivale a p95 ≤ 500 ms) |
| Presupuesto de error | 1 %: 10 fallos por cada 1,000 solicitudes | 5 %: 50 solicitudes lentas por cada 1,000 |
| Fuente | `monolito_` e `inventory_grpc_server_requests_total` | `inventory_grpc_server_request_duration_seconds_bucket` |

**Fallo del sistema:** códigos gRPC Unknown, DeadlineExceeded, Unimplemented, Internal, Unavailable, DataLoss y
ResourceExhausted. Los demás (por ejemplo FailedPrecondition por asiento ocupado) son respuestas correctas.

**Presupuesto restante** = 1 − (proporción de fallos en 7 días ÷ presupuesto). 100 % es intacto; 0 % es agotado.

## Alertas

| Alerta | Condición | Por qué ese valor |
|---|---|---|
| `PresupuestoErrorConsumoRapido` (crítica) | Consumo > 14.4x en 1 h y en 5 min | A 14.4x el presupuesto de 7 días dura unas 12 horas |
| `PresupuestoErrorConsumoLento` (aviso) | Consumo > 6x en 6 h y en 30 min | A 6x dura unas 28 horas |
| `PresupuestoErrorAgotado` (crítica) | Restante ≤ 0 | Se congelan los cambios que no mejoren la confiabilidad |
| `LatenciaReservaAlta` (aviso) | p95 > 500 ms por 1 min | Aviso temprano, antes de gastar mucho presupuesto |

La ventana larga confirma que el daño es real; la corta hace que la alerta se apague pronto al recuperarse.
