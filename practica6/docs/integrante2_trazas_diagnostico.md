# Integrante 2: Inventario, trazas y diagnóstico

## Alcance implementado

Inventario expone `InventarioService/ReservarAsiento` por gRPC en `50051` y las métricas/health checks por HTTP en `8082`. La reserva es idempotente para la misma orden y asiento; una orden distinta recibe `reservado=false` si el asiento ya está tomado.

El handler de OpenTelemetry para gRPC crea el span servidor y extrae el contexto W3C enviado por Órdenes. La lógica de reserva crea el span `inventario.reservar_asiento`. Las métricas RED usan únicamente `service`, `method` y `code`; nunca incluyen `orden_id` o `asiento` como etiquetas. La métrica de negocio `ticketera_inventario_reservas_total{status}` cuenta `reserved`, `rejected` y `error`. Cada evento de log sale como JSON e incluye `servicio`, `nivel`, `mensaje`, `trace_id` y `span_id`.

## Muestreo y matriz de decisión

| Decisión | Configuración | Motivo |
|---|---|---|
| Política | `parentbased_traceidratio` | Respeta el indicador de muestreo que llega con el contexto W3C y aplica una tasa fija a las trazas raíz. Los servicios hijos conservan la decisión del padre. |
| Tasa del laboratorio | `1.0` (100 %) | El tráfico de la práctica es bajo y se necesita mostrar cada compra de punta a punta durante el diagnóstico. Órdenes, Inventario y Pagos comparten la misma política y tasa. |
| Ajuste para mayor volumen | Bajar `OTEL_TRACES_SAMPLER_ARG` en todos los servicios | Reduce almacenamiento y tráfico. Debe cambiarse de manera coordinada y verificarse que Pagos herede el contexto recibido de Kafka. |

Jaeger usa memoria con un tope de 25 000 trazas y pierde datos al reiniciar. Ese tope controla el uso de memoria, no una expiración exacta de 24 horas; la configuración queda declarada en `helm/jaeger-values.yaml`.

**¿Qué se pierde con el muestreo y cómo se decide cuánto muestrear?** Las trazas no seleccionadas no llegan al backend: se pierde su secuencia de spans y, con ella, la explicación detallada de solicitudes individuales. Con muestreo probabilístico también pueden quedar fuera errores raros o latencias poco frecuentes. La tasa se elige según el volumen, el presupuesto de almacenamiento y el nivel de detalle que exijan los SLO y el diagnóstico. Para esta demostración se usa 100 %; en producción se reduce con datos de volumen y se puede evaluar muestreo por cola para conservar trazas lentas o fallidas.

## Despliegue

Desde `practica6/`, con el clúster kind de la práctica disponible:

```bash
helm repo add jaegertracing https://jaegertracing.github.io/helm-charts --force-update
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts --force-update
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts --force-update
helm repo add grafana-community https://grafana-community.github.io/helm-charts --force-update
helm repo add grafana https://grafana.github.io/helm-charts --force-update
helm repo update prometheus-community jaegertracing open-telemetry grafana-community grafana
kubectl create namespace observability --dry-run=client -o yaml | kubectl apply -f -
helm upgrade --install jaeger jaegertracing/jaeger --version 4.2.0 \
  -n observability -f helm/jaeger-values.yaml --wait --timeout 10m
helm upgrade --install otel-collector open-telemetry/opentelemetry-collector --version 0.182.0 \
  -n observability -f helm/otel-collector-values.yaml --wait --timeout 10m
helm upgrade --install loki grafana-community/loki --version 22.6.1 \
  -n observability -f helm/loki-values.yaml --wait --timeout 10m
helm upgrade --install alloy grafana/alloy --version 1.17.0 \
  -n observability -f helm/alloy-values.yaml --wait --timeout 10m
docker build -f inventario/Dockerfile -t ticketera-inventario:p6 .
kind load docker-image ticketera-inventario:p6 --name "${CLUSTER:-ticketera-cluster}"
docker build -f pagos/Dockerfile -t ticketera-pagos:p6 .
kind load docker-image ticketera-pagos:p6 --name "${CLUSTER:-ticketera-cluster}"
kubectl apply -f k8s/inventario.yaml -f k8s/ordenes.yaml -f k8s/pagos.yaml
kubectl apply -f k8s/servicemonitors.yaml -f k8s/datasource-jaeger.yaml -f k8s/datasource-loki.yaml
kubectl apply -f dashboards/servicios-configmap.yaml
```

El script `scripts/desplegar.sh` realiza estos pasos junto con el stack común. Si el clúster kind tiene otro nombre, definir `CLUSTER` antes de ejecutarlo.

## Diagnóstico guiado de latencia

1. Confirmar en Grafana que el dashboard `Ticketera - Servicios RED` muestra las series de `inventario` y que el ServiceMonitor correspondiente está `UP`.
2. Activar la latencia artificial. En una terminal, abrir el port-forward; en otra, generar tráfico. El script `k6/compras.js` ya usa `http://localhost:8081` por defecto.

   ```bash
   kubectl set env deploy/inventario -n ticketera \
     FAULT_ENABLED=true FAULT_LATENCY_MS=1500 FAULT_ERROR_RATE=0
   # Terminal A
   kubectl port-forward -n ticketera svc/ordenes 8081:8081
   # Terminal B
   k6 run k6/compras.js
   ```

3. En el dashboard RED, filtrar `service=inventario` y revisar p95/p99. La regla `LatenciaP95Alta` usa el umbral estático de 1 s configurado en `k8s/prometheusrule.yaml`.
4. En Jaeger, buscar el servicio `ordenes` y abrir una traza de compra. Deben verse los spans de Órdenes, el span gRPC del servidor Inventario y el span consumidor Kafka de Pagos bajo el mismo `trace_id`.
5. Abrir el enlace de logs desde el span de Inventario. El botón **Related logs** consulta Loki por el `trace_id` de la traza; Alloy conserva `trace_id` y `span_id` dentro de la línea JSON y deja `namespace`, `app` y `level` como etiquetas de baja cardinalidad.
6. Consultar el log de la traza en Loki, por ejemplo: `{namespace="ticketera", app="inventario"} | json | trace_id="<trace_id>"`.
7. Desactivar la falla al terminar:

   ```bash
   kubectl set env deploy/inventario -n ticketera \
     FAULT_ENABLED=false FAULT_LATENCY_MS=0 FAULT_ERROR_RATE=0
   ```

## Evidencia de ejecución

Las salidas reales de la ejecución se guardan en `docs/evidencias/integrante2/`. La traza se considera completa cuando el mismo `trace_id` aparece en Órdenes → Inventario → Pagos, y ese identificador permite filtrar las líneas JSON en Loki.

## Diagrama

El fuente crudo está en [`diagramas/senales.mmd`](diagramas/senales.mmd). Incluye la propagación gRPC/Kafka, la ruta de OTLP con batch, la ruta de logs y los enlaces en ambas direcciones entre trazas y logs.
