# Práctica 6: observabilidad de la ticketera (Grupo 5)

## Índice
1. [Introducción](#1-introducción)
2. [Arquitectura y flujo de señales](#2-arquitectura-y-flujo-de-señales)
3. [Cómo levantarlo](#3-cómo-levantarlo)
4. [Métricas y alertas](#4-métricas-y-alertas)
5. [Logs con Loki y consultas LogQL](#5-logs-con-loki-y-consultas-logql)
6. [Trazas y muestreo](#6-trazas-y-muestreo)
7. [Grafana: correlación y dashboards como código](#7-grafana-correlación-y-dashboards-como-código)
8. [Matriz de decisiones](#8-matriz-de-decisiones)
9. [Diagnóstico guiado](#9-diagnóstico-guiado)
10. [Guía de fallas en vivo](#10-guía-de-fallas-en-vivo)
11. [Evidencias](#11-evidencias)
12. [Conclusiones](#12-conclusiones)

## 1. Introducción
Una compra atraviesa tres servicios: Órdenes reserva el asiento en Inventario por gRPC y publica un evento
en Kafka que Pagos consume. Cuando algo sale mal, las tres señales responden preguntas distintas: la
**métrica** avisa que hay un problema, la **traza** muestra en qué servicio y los **logs** explican por qué.

| Servicio | Lenguaje | Papel | Span manual | Métrica de negocio |
|---|---|---|---|---|
| Órdenes | Go | HTTP, cliente gRPC, productor Kafka | `orden.crear` | `ticketera_ordenes_creadas_total` |
| Inventario | Go | servidor gRPC | `inventario.reservar_asiento` | `ticketera_inventario_reservas_total` |
| Pagos | Java (Spring Boot) | consumidor Kafka, cobro con reintentos y DLQ | `pagos.cobrar` | `ticketera_pagos_rechazados_total` |

Detalle por integrante: [métricas y alertas](docs/integrante1_metricas_alertas.md) ·
[trazas y diagnóstico](docs/integrante2_trazas_diagnostico.md) · [contrato común](CONTRATO_INTEGRACION.md).

## 2. Arquitectura y flujo de señales
Fuente editable del diagrama: [`docs/diagramas/senales.mmd`](docs/diagramas/senales.mmd).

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

## 3. Cómo levantarlo
> Para el día de la calificación, sigue el [manual de calificación](docs/manual_calificacion.md): preparación, demostración y scripts de cada falla.

Requisitos: Docker (se recomiendan 8 GB o más), `kind`, `kubectl`, `helm`, `k6` y Git Bash. Desde `practica6/`:

```bash
./scripts/levantar_base.sh          # kind, Strimzi, Kafka, Apicurio y Redis
./scripts/desplegar.sh              # Helm, imágenes, servicios, reglas y dashboards
./scripts/verificar_integrante1.sh
./scripts/verificar_integrante3.sh  # prueba completa a través de Grafana
```

> `levantar_base.sh` reutiliza los manifiestos de la Práctica 3 **sin sus aplicaciones**. Su `consumidor`
> usa el mismo grupo `pagos`: tomaría parte de los mensajes y, como no propaga `traceparent`, partiría la
> traza. `desplegar.sh` se detiene si lo encuentra activo.

**Webhook de Discord.** En un servidor propio: *Editar canal → Integraciones → Webhooks → Nuevo webhook →
Copiar URL*. `desplegar.sh` la pide sin mostrarla y la guarda en un Secret; nunca va a Git. Para cambiarla:
`DISCORD_WEBHOOK_URL='https://…' ./scripts/desplegar.sh`.

**Accesos** (cada uno en su terminal):

```bash
kubectl port-forward -n monitoring svc/monitoring-grafana 3000:80   # http://localhost:3000, usuario admin
kubectl port-forward -n ticketera svc/ordenes 8081:8081             # API que usa k6
kubectl get secret monitoring-grafana -n monitoring -o jsonpath='{.data.admin-password}' | base64 -d
```

**Tráfico continuo:**

```bash
k6 run k6/compras.js                        # 2 h, 5 usuarios, 2 % de pagos rechazados
k6 run -e PORC_RECHAZO=25 k6/compras.js     # dispara TasaDeErroresAlta en pagos
```

**Fallas controladas** (los tres servicios usan las mismas variables):

```bash
kubectl set env deploy/pagos -n ticketera FAULT_ENABLED=true FAULT_LATENCY_MS=1500 FAULT_ERROR_RATE=0.3
kubectl set env deploy/pagos -n ticketera FAULT_ENABLED- FAULT_LATENCY_MS- FAULT_ERROR_RATE-   # volver al ConfigMap
```

En Pagos, `FAULT_ERROR_RATE` es la proporción de órdenes rechazadas y `FAULT_LATENCY_MS` se suma a cada intento de cobro.

## 4. Métricas y alertas
Los tres servicios publican `ticketera_requests_total`, `ticketera_request_errors_total` y
`ticketera_request_duration_seconds` con las etiquetas `service`, `method` y `code`. El catálogo completo
está en el [documento del integrante 1](docs/integrante1_metricas_alertas.md#catálogo-de-métricas).

Valores de `code` en Pagos: `OK`, `DUPLICATE`, `REJECTED` (cobro rechazado tras los reintentos), `INVALID`
(mensaje ilegible) y `ERROR` (infraestructura). Los tres últimos cuentan como error.

| Alerta | Condición | Dashboard enlazado |
|---|---|---|
| `TasaDeErroresAlta` | errores > 5 % durante 5 min | Servicios RED |
| `LatenciaP95Alta` | p95 > 1 s durante 2 min | Servicios RED |
| `PodReiniciando` | algún reinicio en 10 min | Kubernetes |

## 5. Logs con Loki y consultas LogQL
Cada línea es un JSON con `timestamp`, `nivel`, `servicio`, `mensaje`, `trace_id` y `span_id`. Fuera de una
petición (por ejemplo, al arrancar) los dos ids van vacíos.

- **Alloy** lee los logs por la API de Kubernetes y los envía a Loki. Corre como Deployment de una réplica: como
  DaemonSet, cada nodo leería todos los pods y duplicaría las líneas.
- **Loki** corre en modo single binary con retención de 24 h.
- **Etiquetas:** solo `namespace`, `app` y `level`. Se apagó `discover_service_name`, porque Loki 3 agrega
  por su cuenta la etiqueta `service_name`. `trace_id` no es etiqueta: crearía un stream por compra.

```logql
# Todo lo que pasó en una compra, en los tres servicios
{namespace="ticketera"} |= "<trace_id>"

# Advertencias y errores de un servicio
{namespace="ticketera", app="pagos", level=~"WARN|ERROR"} | json | line_format "{{.mensaje}}"

# Falla escondida: latencia o errores activados por configuración
{namespace="ticketera"} |= "falla controlada"

# Compras lentas según el log de Órdenes
{app="ordenes"} | json | duracion_ms > 1000

# Errores por minuto y servicio
sum by (app) (count_over_time({namespace="ticketera", level="ERROR"}[1m]))

# Un servicio no puede exportar trazas (Collector caído o endpoint OTLP incorrecto)
{namespace="ticketera"} |~ "error de OpenTelemetry|Failed to export spans"
```

## 6. Trazas y muestreo
`traceparent` viaja en la metadata de gRPC y en los headers de Kafka, así que la compra es una sola traza:

```text
ordenes     POST /api/compras
└─ ordenes     orden.crear                                   (manual)
   ├─ ordenes     InventarioService/ReservarAsiento          (cliente gRPC, automático)
   │  └─ inventario  InventarioService/ReservarAsiento       (servidor gRPC, automático)
   │     └─ inventario  inventario.reservar_asiento          (manual)
   └─ ordenes     publish ordenes.creadas                    (traceparent en headers)
      └─ pagos       pagos.consume.ordenes_creadas
         ├─ pagos       pagos.cobrar                         (manual, uno por intento)
         └─ pagos       publish pagos.procesados | ordenes.dlq
```

El Collector recibe OTLP, agrupa con `batch` (5 s) y envía a Jaeger; por eso una traza nueva tarda unos
10 segundos en verse completa. Política: `parentbased_traceidratio` al 100 %.

## 7. Grafana: correlación y dashboards como código
| Dashboard | Contenido | Archivo |
|---|---|---|
| Servicios RED | p50, p95 y p99 por método, tasa y porcentaje de errores | `dashboards/servicios.json` |
| Kubernetes | CPU, memoria, reinicios y réplicas disponibles | `dashboards/kubernetes.json` |
| Negocio | órdenes/min, pagos rechazados y lag de Kafka | `dashboards/negocio.json` |

El JSON es la fuente; `./scripts/generar_configmaps.sh` genera los ConfigMaps, que el sidecar de Grafana
carga por la etiqueta `grafana_dashboard: "1"`.

- **Log → traza:** al abrir una línea en Loki, el derived field `TraceID` muestra **Ver traza**.
- **Traza → logs:** al abrir un span en Jaeger, **Related logs** consulta Loki por el `trace_id`. Usa una consulta
  propia porque Jaeger no guarda `service.name` como tag y el mapeo por tags ocultaba el botón.

## 8. Matriz de decisiones
| Pregunta | Respuesta |
|---|---|
| ¿Por qué no usar el ID del usuario como etiqueta en Prometheus? | Cada valor crea una serie nueva y los usuarios no tienen límite. Las series se multiplican por método, código y buckets, agotan la memoria y vuelven lentas las consultas. Ese detalle va en logs y trazas. [Desarrollo](docs/integrante1_metricas_alertas.md#decisión-técnica-por-qué-no-usar-el-id-del-usuario-como-etiqueta) |
| ¿Qué se pierde con el muestreo y cómo se decide cuánto muestrear? | Se pierde el detalle de las trazas descartadas, incluidos errores raros. Se decide según volumen, costo de almacenamiento y necesidad de diagnóstico. Aquí 100 %, porque hay poco tráfico. [Desarrollo](docs/integrante2_trazas_diagnostico.md#muestreo-y-matriz-de-decisión) |

## 9. Diagnóstico guiado
Con k6 corriendo, se activa la latencia en Inventario:

```bash
kubectl set env deploy/inventario -n ticketera FAULT_ENABLED=true FAULT_LATENCY_MS=1500
```

1. **Alerta:** a los 2–3 minutos `LatenciaP95Alta` llega con el servicio y el enlace al dashboard.
2. **Dashboard RED:** el p95 de `inventario` y `ordenes` sube a casi 2 s; `pagos` no cambia. Órdenes también
   sube porque espera a Inventario.
3. **Traza:** `inventario.reservar_asiento` ocupa 1.5 s de los 1.51 s de la compra; ahí está el origen.
4. **Logs** (botón *Related logs*): `falla controlada: latencia artificial`, `latencia_ms: 1500`.
5. **Corrección:** `kubectl set env deploy/inventario -n ticketera FAULT_ENABLED- FAULT_LATENCY_MS-`

Inventario guarda los asientos en memoria: al reiniciarse el pod las reservas se pierden.

## 10. Guía de fallas en vivo
Se diagnostica en Grafana y se corrige con `kubectl` desde `practica6/`. Cada falla tiene un script para
ensayarla y corregirla: ver el [manual de calificación](docs/manual_calificacion.md#5-las-seis-fallas-en-vivo).

| Falla | Cómo se ve en Grafana | Corrección |
|---|---|---|
| Selector de un ServiceMonitor | *Explore → Prometheus*: `up{job=~"ordenes\|inventario\|pagos"}` devuelve menos de 3 series y los paneles de ese servicio quedan vacíos, pero sus logs siguen llegando | `kubectl apply -f k8s/servicemonitors.yaml` |
| Collector detenido | Dashboard Kubernetes: `observability/otel-collector` en 0. **Los tres** servicios registran `connection refused` y no hay trazas nuevas | `kubectl scale deploy/otel-collector -n observability --replicas=1` |
| Endpoint OTLP cambiado | Las trazas aparecen incompletas: falta **un solo** servicio y el Collector está en 1. Ese servicio registra `error de OpenTelemetry` o `Failed to export spans` | `kubectl set env deploy/<servicio> -n ticketera OTEL_EXPORTER_OTLP_ENDPOINT-`; si cambiaron el ConfigMap, `kubectl apply -f k8s/<servicio>.yaml` y `kubectl rollout restart deploy/<servicio> -n ticketera` |
| Fuente de datos eliminada | *Connections → Data sources*: falta la fuente; los paneles o enlaces dan "data source not found". Si borran el ConfigMap, la fuente sigue visible hasta que Grafana se reinicia | Loki o Jaeger: `kubectl apply -f k8s/datasource-loki.yaml -f k8s/datasource-jaeger.yaml` (vuelve en segundos). Prometheus: el `helm upgrade` de abajo |
| Ruta de Alertmanager | *Alerting* muestra la alerta en Firing, pero no llega a Discord. `time() - alertmanager_config_last_reload_success_timestamp_seconds` es bajo: alguien recargó la configuración hace poco. Si el webhook es incorrecto, sube `alertmanager_notifications_failed_total{integration="discord"}` | `helm upgrade monitoring prometheus-community/kube-prometheus-stack --version 96.9.1 -n monitoring -f helm/kube-prometheus-stack-values.yaml` (tarda de 1 a 2 minutos; con Helm 4 agrega `--server-side=true --force-conflicts`). Si cambiaron el webhook: `DISCORD_WEBHOOK_URL='…' ./scripts/desplegar.sh` |
| Falla escondida en un servicio | RED: suben el p95 o los errores. La traza muestra el span lento o en rojo, y `{namespace="ticketera"} \|= "falla controlada"` dice cuál es | `kubectl set env deploy/<servicio> -n ticketera FAULT_ENABLED- FAULT_LATENCY_MS- FAULT_ERROR_RATE-`; si está en el ConfigMap, aplicarlo de nuevo y reiniciar |

Si el p95 sube en Órdenes **y** en Inventario, el origen es Inventario. Si solo sube en Órdenes, la falla está en Órdenes.
Con muchos rechazos (`PORC_RECHAZO=25`) también crece el lag: cada orden rechazada ocupa a Pagos cerca de 0.9 s por los reintentos.

## 11. Evidencias
Ejecución del 24 de diciembre de 2026 en un clúster kind de un nodo.

| Evidencia | Qué demuestra |
|---|---|
| [traza-completa.png](docs/evidencias/integrante3/traza-completa.png) | una compra con pago rechazado: 11 spans y 3 servicios en una sola traza |
| [log-a-traza.png](docs/evidencias/integrante3/log-a-traza.png) | clic en *Ver traza* desde Loki |
| [traza-a-logs.png](docs/evidencias/integrante3/traza-a-logs.png) | clic en *Related logs* desde el span de Inventario |
| [logs-de-la-traza.png](docs/evidencias/integrante3/logs-de-la-traza.png) | logs de los tres servicios con el mismo `trace_id` |
| [dashboard-servicios.png](docs/evidencias/integrante3/dashboard-servicios.png) | p95 con 1.5 s de latencia en Inventario y errores sobre 5 % en Pagos |
| [dashboard-kubernetes.png](docs/evidencias/integrante3/dashboard-kubernetes.png) | CPU, memoria y el reinicio provocado |
| [dashboard-negocio.png](docs/evidencias/integrante3/dashboard-negocio.png) | órdenes, pagos rechazados y lag |
| [alertas-firing.png](docs/evidencias/integrante3/alertas-firing.png) | las tres reglas en Firing |
| [notificaciones-alertmanager.json](docs/evidencias/integrante3/notificaciones-alertmanager.json) | mensajes enviados por Alertmanager, recibidos en un webhook de prueba local (no en Discord) |
| [verificacion.txt](docs/evidencias/integrante3/verificacion.txt) | salida de `verificar_integrante3.sh` |

Anteriores: [integrante 1](docs/evidencias/) (Discord, targets y dashboard) e
[integrante 2](docs/evidencias/integrante2/README.md) (datos en JSON).

## 12. Conclusiones
- **Ninguna señal basta sola.** La alerta señaló a dos servicios (Órdenes e Inventario); solo la traza mostró
  cuál era la causa y cuál la víctima, y solo el log dijo por qué.
- **Propagar el contexto por Kafka es lo que más fácil se rompe.** Un solo consumidor sin `traceparent` en el
  mismo grupo deja compras a medias sin que falle nada visible.
- **Una respuesta 201 no significa que la compra terminó bien.** El rechazo de un pago ocurre después, de forma
  asíncrona; si Pagos no lo cuenta como error, ninguna alerta se entera.
- **La cardinalidad se cuida igual en Loki que en Prometheus:** pocas etiquetas fijas y el resto dentro de la línea.
- **La configuración como código acorta la recuperación:** datasources, reglas, dashboards y targets vuelven con
  un `kubectl apply`.
- **Hay que probar los enlaces, no solo configurarlos.** El de traza a logs estaba declarado y Grafana no lo mostraba.
