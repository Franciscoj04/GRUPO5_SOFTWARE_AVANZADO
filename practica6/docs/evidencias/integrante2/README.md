# Evidencia de Integrante 2

## Flujo integrado

El ensayo corrió en el clúster local `kind-ticketera-cluster` con Kafka, Órdenes, Inventario, Pagos, OpenTelemetry Collector, Jaeger, Prometheus, Grafana, Alloy y Loki.

- `k6-summary-repeticion.json`: 415 compras, 0 fallidas y p95 HTTP de 1517.7 ms, con la demora artificial de 1500 ms en Inventario.
- `prometheus-p95.json`: series RED por servicio y método. En el intervalo de latencia, Prometheus estimó p95 ≈ 1.975 s para Inventario y Órdenes; la cuantización viene de los buckets del histograma.
- `alerta-latencia-p95.json`: serie histórica `ALERTS{alertname="LatenciaP95Alta",alertstate="firing"}` obtenida de Prometheus durante el ensayo. La regla llegó a `firing` para Inventario y Órdenes.
- `traza-completa.json`: una traza con siete spans de Órdenes, Inventario y Pagos. El span de Pagos tiene como padre el span `publish ordenes.creadas`; Inventario muestra el span gRPC automático y el span manual.
- `logs-mismo-trace.json`: cinco líneas JSON consultadas en Loki con el mismo `trace_id`, en los tres servicios.
- `dashboard-red.json` y `grafana-datasources.json`: dashboard RED recuperado de Grafana y datasources provisionadas con UID `jaeger`, `loki` y `prometheus`; incluye los enlaces de traza ↔ logs.
- `targets-ticketera.json`: targets de Órdenes, Inventario, Pagos y Kafka Exporter en estado `up`.
- `k6-run.txt` y `k6-repeticion.txt`: salida de las dos ejecuciones de carga.

La primera corrida tuvo 25 errores transitorios al reemplazar el pod de Inventario; se repitió con nombres de asiento únicos y servicios estables, y la segunda corrida terminó sin solicitudes fallidas. El archivo `k6/compras.js` ahora incorpora un `RUN_ID` por ejecución para que las reservas no colisionen al repetir el ensayo.

Al terminar la captura se desactivó la latencia artificial en Inventario.
