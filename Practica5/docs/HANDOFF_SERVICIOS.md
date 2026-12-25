# Guía de Entrega — Servicios gRPC (Integrante 1)

## Versiones y artefactos detectados (para el pod agente de Jenkins)
- **Go:** go version go1.27.5 linux/amd64
- **Java:** openjdk version "21.0.13.1" 2026-11-17
- **Maven:** [1mApache Maven 3.8.7[m
- **Usuario no root catalogo:** 10001:10001
- **Usuario no root notificaciones:** 10001:10001
- **Archivos de prueba catalogo:** services/catalogo/integration_test.go services/catalogo/server_test.go 
- **Archivos de prueba notificaciones:** services/notificaciones/src/test/java/gt/edu/usac/notificaciones/NotificacionServiceTest.java services/notificaciones/src/test/java/gt/edu/usac/notificaciones/NotificacionesIntegracionTest.java 
- **Reporte JUnit catalogo:** services/catalogo/junit-integracion-catalogo.xml services/catalogo/junit-catalogo.xml 

## 1. Estructura y puertos

| Servicio | Carpeta (detección de cambios) | Lenguaje | Puerto gRPC | Contrato `.proto` |
|---|---|---|---|---|
| `catalogo` | `Practica5/services/catalogo` | Go | `50051` | `services/catalogo/proto/catalogo.proto` |
| `notificaciones` | `Practica5/services/notificaciones` | Spring Boot / Java 21 (Maven) | `50052` | `services/notificaciones/src/main/proto/notificaciones.proto` |

## 2. Dockerfiles para Kaniko

- **Catalogo:** contexto `Practica5/services/catalogo`, Dockerfile `Practica5/services/catalogo/Dockerfile`. Incluir los stubs `.pb.go` en el repositorio para no necesitar `protoc` en Jenkins ni en Kaniko.
- **Notificaciones:** contexto `Practica5/services/notificaciones`, Dockerfile `Practica5/services/notificaciones/Dockerfile`. Maven genera las clases de `notificaciones.proto` automáticamente con `protobuf-maven-plugin:0.6.1`.
- **Tags:** etiquetar siempre con el hash corto del commit (nunca usar `latest`).

## 3. Comandos de compilación, pruebas y reportes JUnit

### Servicio `catalogo` (Go)
```bash
set -o pipefail
cd Practica5/services/catalogo
go test -v ./... 2>&1 | go-junit-report > junit-catalogo.xml
```
- **Reporte JUnit para Jenkins:** `Practica5/services/catalogo/junit-catalogo.xml`.
- `set -o pipefail` asegura que si `go test` falla, la etapa de Jenkins falle aunque `go-junit-report` termine bien (si usan otra versión del binario en el agente, revisen sus opciones con `go-junit-report -h`).

### Servicio `notificaciones` (Java 21 + Maven)
```bash
cd Practica5/services/notificaciones
mvn test
```
- **Reportes JUnit para Jenkins:** `Practica5/services/notificaciones/target/surefire-reports/*.xml`.
- Ejecuta las pruebas unitarias (`NotificacionServiceTest`) y de integración (`NotificacionesIntegracionTest`).

## 4. Variables de entorno (ConfigMap vs Secret en Helm)

| Variable | Recurso Helm | Default | Uso |
|---|---|---|---|
| `GRPC_PORT` | `ConfigMap` | `50051` / `50052` | Puerto de escucha gRPC |
| `APP_ENV` | `ConfigMap` | `local` | Ambiente (`staging` / `produccion`) |
| `LOG_LEVEL` | `ConfigMap` | `info` | Nivel de logs |
| `FORCE_UNHEALTHY` | `ConfigMap` | `false` | Con `true`, `grpc.health.v1.Health/Check` responde `NOT_SERVING` |
| `SERVICE_TOKEN` | `Secret` (`secretKeyRef`) | vacío | Referencia de secreto sin valores reales en el repo |

## 5. Health check y smoke tests con `grpcurl`

Ambos servicios registran `grpc.health.v1.Health` y **gRPC Reflection** (no hace falta pasar el `.proto`).

```bash
# Health check (probes y smoke test)
grpcurl -plaintext -d '{"service":""}' <HOST>:50051 grpc.health.v1.Health/Check
grpcurl -plaintext -d '{"service":""}' <HOST>:50052 grpc.health.v1.Health/Check

# Smoke tests de negocio
grpcurl -plaintext -d '{}' <HOST>:50051 ticketera.catalogo.v1.CatalogoService/ListarBoletos
grpcurl -plaintext -d '{"id":"<ID_DE_LISTAR_BOLETOS>"}' <HOST>:50051 ticketera.catalogo.v1.CatalogoService/ObtenerBoleto
grpcurl -plaintext -d '{"destinatario":"usuario@usac.edu.gt","mensaje":"Boleto confirmado"}' <HOST>:50052 ticketera.notificaciones.v1.NotificacionService/EnviarNotificacion
```
- Sano: `{"status": "SERVING"}`.
- Con `FORCE_UNHEALTHY=true`: `{"status": "NOT_SERVING"}`.

## 6. Cómo provocar las demostraciones de la rúbrica

- **Falla temprana (prueba rota):** romper temporalmente una aserción en `NotificacionServiceTest.java` o en un `*_test.go` de `catalogo` y hacer push; el pipeline debe frenar antes de construir/desplegar la imagen.
- **Rollback automático (readiness probe fallido):** desplegar con `FORCE_UNHEALTHY=true`; el health check devuelve `NOT_SERVING` y `helm upgrade --install --atomic --wait` revierte automáticamente a la revisión anterior.

## 7. Validación local ejecutada
- `notificaciones`: 3 pruebas unitarias y 2 de integración aprobadas (`BUILD SUCCESS`), XML generados en `target/surefire-reports/`.
- Imágenes construidas con tags explícitos (`catalogo:local-v1` y `notificaciones:local-v1`).
- `EnviarNotificacion` respondió `{"estado": "ENVIADA"}`.
- `FORCE_UNHEALTHY=true` devolvió `{"status": "NOT_SERVING"}` en ambos servicios.
- Contenedores temporales detenidos y eliminados.
