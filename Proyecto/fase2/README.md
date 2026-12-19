# Proyecto Ticketera — Fase 2

Esta carpeta contiene una copia versionada de Fase 1 y la extracción incremental del servicio
Inventario. Se creó desde el commit actual de `develop` para conservar el monolito y su historial;
los cambios de Fase 2 no modifican `Proyecto/fase1`.

## Estructura

- `monolito/`: snapshot de Fase 1 con el enrutamiento Strangler Fig hacia Inventario.
- `services/inventory/`: servicio Go independiente, base PostgreSQL propia, gRPC, Outbox/Avro,
  Event Sourcing, proyecciones CQRS, health, métricas RED e imagen no root.
- `docs/adr/`: ADR de extracción y migración de datos.
- `docs/diagrams/`: fuentes Mermaid de contenedores, Strangler Fig y Saga.

## Integración local

El `docker-compose.yml` de `monolito/` levanta Inventario con PostgreSQL independiente, migra
Fase 1 al arrancar por primera vez y apunta el monolito al servicio por gRPC. En despliegues propios,
configurar `INVENTORY_GRPC_TARGET` e `INVENTORY_INTERNAL_TOKEN` con un secreto seguro compartido.
El monolito rechaza el arranque si falta el destino remoto y no tiene fallback a las tablas de
Inventario.

Las migraciones y validaciones están en
[`services/inventory/README.md`](services/inventory/README.md). El diagrama de arquitectura está en
[`docs/diagrams/c4-containers.mmd`](docs/diagrams/c4-containers.mmd).

La integración final requiere coordinar con los otros integrantes los nombres de servicios, puertos,
Secrets, PostgreSQL, tópicos, rutas de fachada y despliegues Kubernetes/Helm. No contiene claves
reales ni presupone que infraestructura compartida ya esté desplegada.

## Despliegue en Kubernetes y calificación (Plataforma / Operación)
- **Levantar y probar todo:** [`docs/manual-calificacion.md`](docs/manual-calificacion.md) (un comando: `scripts/k8s/00-levantar-todo.sh`).
- Infraestructura: `k8s/` (namespaces, datos, Strimzi, plataforma, observabilidad), `helm/{monolito,inventory,payments}`, `Jenkinsfile`, `observability/grafana/*.json`.
- Plataforma y decisiones: [`docs/plataforma.md`](docs/plataforma.md), ADR-09 (Kafka/KRaft/RF) y ADR-10 (Outbox por lotes). Resultados: [`docs/reporte-venta-flash.md`](docs/reporte-venta-flash.md). Fallas: [`docs/runbook.md`](docs/runbook.md).
- Diagrama de despliegue: [`docs/diagrams/k8s-despliegue.mmd`](docs/diagrams/k8s-despliegue.mmd). Evidencias: `docs/evidencias/`.
