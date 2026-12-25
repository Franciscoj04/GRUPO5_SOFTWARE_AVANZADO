# Integrante 1: métricas, alertas y dashboard de negocio

## Flujo de señales
Fuente editable: `diagramas/senales.mmd`.

```mermaid
flowchart LR
  K6[k6] -->|HTTP| O[Órdenes · Go]
  O -->|gRPC · traceparent| I[Inventario · Go]
  O -->|Kafka · traceparent| K[(ordenes.creadas)] -->|extrae contexto| P[Pagos · Java]

  O & I & P -.->|/metrics · métricas RED| PR[Prometheus]
  KE[kafka-exporter] -.->|lag de consumer group| PR
  KSM[kube-state-metrics] -.->|reinicios de pods| PR
  PR --> AM[Alertmanager] --> D[Discord]

  O & I & P -.->|OTLP gRPC| C[OpenTelemetry Collector]
  C -->|procesador batch| J[Jaeger All-in-One]
  O & I & P -.->|stdout · JSON con trace_id| AL[Grafana Alloy] --> L[Loki]

  PR & L & J --> G[Grafana]
  J -.->|trace → logs · Loki UID loki| G
  L -.->|derived field · trace_id → Jaeger UID jaeger| G
```

## Catálogo de métricas
| Nombre | Tipo | Etiquetas propias | Origen | Uso |
|---|---|---|---|---|
| ticketera_requests_total | counter | service, method, code | cada servicio | tasa de peticiones |
| ticketera_request_errors_total | counter | service, method, code | cada servicio | errores (5xx, gRPC o cobro rechazado) y alerta |
| ticketera_request_duration_seconds | histogram | service, method, code | cada servicio | p50, p95, p99 |
| ticketera_ordenes_creadas_total | counter | status | Órdenes | órdenes por minuto |
| ticketera_pagos_rechazados_total | counter | (ninguna) | Pagos | rechazos |
| ticketera_inventario_reservas_total | counter | status | Inventario | resultado de las reservas |
| kafka_consumergroup_lag | gauge | consumergroup, topic, partition | kafka-exporter | atraso de Pagos |
| kube_pod_container_status_restarts_total | counter | namespace, pod, container | kube-state-metrics | reinicios |

## Decisión técnica: ¿por qué no usar el id del usuario como etiqueta?
Cada combinación distinta de etiquetas es una serie temporal nueva. Un id de usuario no tiene
límite, así que las series crecen con los usuarios (y se multiplican por method, code y cada
bucket del histograma). Eso infla la memoria del head de la TSDB y su índice invertido, vuelve
lentas las consultas y puede tumbar Prometheus por falta de memoria. El detalle por usuario u
orden va en logs y trazas, donde se busca por `trace_id`.

## Alertas (umbrales estáticos)
| Alerta | Condición | Justificación |
|---|---|---|
| TasaDeErroresAlta | errores > 5% durante 5 min | pedido por el enunciado; ignora picos breves |
| LatenciaP95Alta | p95 > 1 s durante 2 min | una compra normal debe tardar mucho menos de 1 s; validar con la línea base |
| PodReiniciando | algún reinicio en 10 min | un servicio sano no se reinicia |

Alertmanager agrupa por `alertname` y `service` (espera 30 s, intervalo 5 min, repite cada 3 h).

## Cómo probar
1. `kubectl port-forward -n ticketera svc/ordenes 8081:8081`
2. `k6 run k6/compras.js`
3. Errores: `kubectl set env deploy/ordenes -n ticketera FAULT_ENABLED=true FAULT_ERROR_RATE=1`
   (la alerta llega en unos 6 minutos).
4. Latencia: `kubectl set env deploy/ordenes -n ticketera FAULT_ENABLED=true FAULT_LATENCY_MS=1500`
5. Revertir: `kubectl set env deploy/ordenes -n ticketera FAULT_ENABLED- FAULT_ERROR_RATE- FAULT_LATENCY_MS-`

## Evidencia
- [Targets UP en Prometheus](evidencias/TargetsenUP.png)
- [Mensaje en Discord con la alerta en Firing](evidencias/Alerta.png)
- [Dashboard de negocio y lag de Kafka](evidencias/dashboard.png) (21 de diciembre, antes de integrar Pagos);
  [versión con pagos rechazados](evidencias/integrante3/dashboard-negocio.png)
