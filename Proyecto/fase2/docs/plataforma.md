# Plataforma Kubernetes — Fase 2 (Integrante 3)

## Qué hay en el repo
| Ruta | Contenido |
|---|---|
| `k8s/base` | namespaces por capa (`aplicacion`, `datos`, `plataforma`, `observabilidad`), plantilla de Secrets (sin valores reales) |
| `k8s/datos` | PostgreSQL ×3 (un StatefulSet+PVC por servicio) y Redis (AOF, PVC) |
| `k8s/strimzi` | `Kafka` KRaft, `KafkaNodePool`, 6 `KafkaTopic` (RF=3, minISR=2) — ver ADR-09 |
| `k8s/plataforma` | Keycloak, Schema Registry, fachada Envoy (Strangler Fig), RBAC y values de Jenkins |
| `k8s/observabilidad` | values de kube-prometheus-stack, PodMonitors (Kafka, kafka-exporter, Envoy), carga de dashboards |
| `helm/{monolito,inventory,payments}` | charts: Deployment (RollingUpdate, probes gRPC startup/readiness/liveness, requests/limits, antiafinidad), Service, ConfigMap, HPA, PDB, ServiceMonitor |
| `scripts/k8s` | instalación numerada y reproducible (`01`…`10`, `99-verificar.sh`) |

## Orden de instalación (clúster kubeadm de la Práctica 4 + ≥2 workers)
```bash
cd Proyecto/fase2/scripts/k8s
./01-base.sh && ./04-secrets.sh && ./02-strimzi.sh && ./05-datos.sh && ./06-plataforma.sh
./07-registrar-esquemas.sh
GRAFANA_PASSWORD=... ./08-observabilidad.sh
TAG=<sha> ./09-apps.sh         # o dejarlo al pipeline Jenkins
./99-verificar.sh              # evidencia: get ns,nodes,svc -A + helm list -A
```

## Decisiones de diseño
- **Datos propios**: `postgres-monolito`, `postgres-inventory`, `postgres-payments` separados; Inventory y Payments aplican sus migraciones/esquema al arrancar. El monolito ya no apunta a tablas de inventario ni de pagos.
- **Fachada**: Envoy en `plataforma` (NodePort 30080, 2 réplicas). `ReservarAsiento` y `ObtenerDisponibilidad` → `inventory`; el resto → `monolito`. Circuit breakers de Envoy (`max_pending_requests`) hacen de backpressure en la entrada.
- **HA**: ≥2 réplicas, `maxUnavailable: 0`, antiafinidad preferida + `topologySpreadConstraints`, PDB `minAvailable: 1`, HPA por CPU (metrics-server). Antiafinidad preferida (no requerida) para que el HPA pueda superar el número de workers.
- **Probes**: gRPC nativo (`grpc.health.v1`) en 50051/50052/50054; startup holgado para payments (JVM).
- **Secrets**: generados por `04-secrets.sh` con valores aleatorios; nunca en git.

## Revisión de las partes de Aplicación (Integrante 1) y Operación (Integrante 2)
Hallazgos que afectan al despliegue (verificados en el código actual de `develop`):
1. **Jenkinsfile — rutas**: usa `fase2/...` pero en el repo la carpeta es `Proyecto/fase2/...`. Hay que ajustar los parámetros `*_CHART` y los `cd`/`--context`, o configurar el job con el repo/`dir('Proyecto')`. *(Operación)*
2. **Charts Helm no existían** (`fase2/helm/*` era una expectativa del Jenkinsfile): ahora están en este PR con `image.repository` e `image.tag`, namespace `aplicacion`. Los nombres de release son `monolito`, `inventory`, `payments`, como espera el Jenkinsfile.
3. **Monolito sin `/metrics`**: no es scrapeable; el chart lo deja con `metrics.enabled=false`. Las métricas RED del flujo completo salen de Envoy, inventory y payments. *(Aplicación decide si añade métricas)*
4. **Inventory**: el `docker-compose` hace healthcheck HTTP en `:9090/metrics` — en k8s se usa el health gRPC en `:50052` (ya registrado en `main.go`).
5. **Payments** habla solo por Kafka (`OrdenCreada` → `PagoAprobado/Rechazado`), no tiene API gRPC de negocio: el circuit breaker/bulkhead del monolito protege ese flujo; en el drill de "borrar pods de Pagos" el síntoma es lag de `pagos-operacion`, no errores gRPC.
6. **Schema Registry**: se despliega Confluent (`cp-schema-registry:7.6.1`) → `http://schema-registry.plataforma.svc.cluster.local:8081`; compatible con `AvroCodec` de payments (`/subjects/<topic>-value/versions`). No hace falta Apicurio.
7. **Registry**: el Jenkinsfile apunta a `docker.io/franciscoj04`; los charts usan el mismo valor por defecto. Falta crear las credenciales `registry-creds` y `kubeconfig-sa` en Jenkins (token en el Secret `jenkins-agent-token`, ns `plataforma`).
8. **Dockerfile payments** compila con tests si no se pasa `SKIP_TESTS`; el pipeline ya los corre antes (`SKIP_TESTS=true`).

## Respuestas para Operación
1. kubeconfig/SSH: se entrega por canal privado (no se versiona). 2. `./99-verificar.sh` genera la salida de `get ns,nodes,svc -A` y `helm list -A`.
3. **Confluent Schema Registry** en `http://schema-registry.plataforma.svc.cluster.local:8081`. 4. **Charts separados** (`helm/monolito`, `helm/inventory`, `helm/payments`); registry: Docker Hub (`docker.io/franciscoj04`) salvo que el equipo decida otro.
Kafka: `ticketera-kafka-bootstrap.datos.svc.cluster.local:9092`. Redis: `redis.datos.svc.cluster.local:6379`.

## Pendiente de validar en un clúster real
Nada de esto se probó contra un clúster (solo `helm lint`/`template` y validación sintáctica de YAML). Verificar en vivo: versión de Kafka soportada por la versión de Strimzi instalada (`spec.kafka.version`), nombre del puerto de métricas de los pods (`tcp-prometheus`), StorageClass, y que `kubectl top` responda para el HPA.

## Validado en kind local (2026-12-18)
Clúster `ticketera-fase2` (`k8s/kind-config.yaml`): 1 control-plane + 2 workers. Instalados y en Running: metrics-server, Strimzi 1.4.0
(Kafka 4.3.0 KRaft, 3 brokers repartidos 2+1, 6 KafkaTopic RF=3), PostgreSQL ×3, Redis, Keycloak, Schema Registry (6 esquemas), Envoy ×2, Jenkins,
y los 3 charts (2 réplicas, HPA leyendo CPU). Humo con k6 (20 VUs, 20 s) por la fachada Envoy: 0 % de errores técnicos, p95 ReservarAsiento ≈ 5 ms.
Cambios hechos al validar: API `kafka.strimzi.io/v1` y Kafka 4.3.0 (Strimzi 1.4 ya no acepta `v1beta2`), `ServiceMonitor` condicionado a que exista el CRD,
selector de antiafinidad corregido. Pendiente: `08-observabilidad.sh` (Prometheus/Grafana) y `kind load` de imágenes con tag `local`.
**La prueba de humo consumió asientos**: antes de la venta flash oficial, recargar el seed (ver `tests/sql/seed_flash_sale_1000.sql`).
