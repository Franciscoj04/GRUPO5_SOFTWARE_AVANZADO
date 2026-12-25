# Guía de defensa

La guía de fallas completa y ensayada está en el [README](../README.md#10-guía-de-fallas-en-vivo).

## Troubleshooting (diagnosticar en Grafana, corregir con kubectl)
| Falla | Cómo verla en Grafana | Corrección |
|---|---|---|
| Selector del ServiceMonitor | Explore: `up{job="ordenes"}` sin datos y paneles vacíos | `kubectl apply -f k8s/servicemonitors.yaml` |
| Ruta de Alertmanager | Alerting muestra la alerta pero Discord no recibe; `rate(alertmanager_notifications_failed_total[5m])` | volver a correr `scripts/desplegar.sh` |
| Falla escondida en Órdenes | subir p95 o errores; en Loki `{app="ordenes"} \| json \| nivel=~"WARN\|ERROR"` | `kubectl get deploy ordenes -n ticketera -o yaml` y el ConfigMap; quitar las variables FAULT_* |
| Endpoint OTLP cambiado | sin trazas nuevas; log "error de OpenTelemetry" | `kubectl set env deploy/ordenes -n ticketera OTEL_EXPORTER_OTLP_ENDPOINT-` |
| Collector detenido | igual que arriba, en los tres servicios | escalar o reinstalar el Collector |
| Fuente de datos borrada | paneles con "datasource not found" | `kubectl apply -f k8s/datasource-loki.yaml -f k8s/datasource-jaeger.yaml`; la de Prometheus vuelve con `scripts/desplegar.sh` |

Las consultas de Loki dependen de la etiqueta que configure Alloy (`app`).

## Preguntas probables
- **rate:** promedio por segundo del aumento de un counter en una ventana; tolera reinicios.
- **histogram_quantile:** estima un percentil a partir de buckets acumulados; hay que conservar `le` en el `sum by`.
- **sum by:** suma series conservando solo las etiquetas indicadas.
- **Histograma vs summary:** el histograma se puede agregar entre pods; los cuantiles de un summary no.
- **ServiceMonitor:** recurso del operador que selecciona Services por labels y genera los targets.
- **honorLabels:** conserva nuestra etiqueta `service`; sin él Prometheus la renombra a `exported_service`.
- **Cardinalidad:** número de series distintas; ver la matriz de decisiones.
- **Lag:** último offset del tópico menos el offset confirmado por el grupo.
- **Agrupación:** junta alertas con las mismas etiquetas en una sola notificación.
- **Propagación:** `traceparent` = versión-traceid-spanid-flags; viaja en metadata gRPC y headers Kafka.
- **Muestreo:** se usa 100% (poco tráfico, es una demo). Muestrear menos ahorra almacenamiento
  pero se pueden perder trazas de errores o lentitud.
