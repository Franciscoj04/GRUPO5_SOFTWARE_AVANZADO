# Implementaciones .NET Aspire 8 y Spring Boot

## Alcance del integrante 2

Esta entrega cubre las actividades B01–B10 de la distribución:

| Actividad | Implementación |
|---|---|
| B01–B03 | .NET Aspire 8 (C#) compila `proto/evento.proto`, carga `data/eventos.json` en memoria, implementa ambos métodos gRPC y expone health check. |
| B04–B06 | Spring Boot (Java 21) compila el mismo `proto/evento.proto`, carga los 1,000 eventos en memoria, implementa ambos métodos y expone health check. |
| B07–B08 | Dockerfiles multi-stage con imágenes runtime mínimas, usuario sin privilegios y versión `1.0.0`. |
| B09–B10 | Integración de los 4 servicios en `docker-compose.yml` con límites de `1.0` vCPU y `512M` por contenedor. |

## Versiones base

| Componente | Versión fijada |
|---|---|
| .NET SDK / Runtime | .NET 8.0 / .NET Aspire 8 (`ServiceDefaults`) |
| gRPC para .NET | `Grpc.AspNetCore` 2.66.0, `Grpc.AspNetCore.HealthChecks` 2.66.0 |
| Java / Spring Boot | Eclipse Temurin JDK/JRE 21, Spring Boot 3.3.5 |
| gRPC para Java | `grpc-server-spring-boot-starter` 3.1.0.RELEASE, `grpc-java` 1.68.1, `protobuf` 3.25.5 |
| Imagen final .NET | `mcr.microsoft.com/dotnet/aspnet:8.0` (usuario `app`) |
| Imagen final Spring Boot | `eclipse-temurin:21-jre-alpine` (usuario `nonroot:nonroot`) |

## Puertos y configuración común

| Servicio | Contenedor | Puerto | Variable de datos | Usuario |
|---|---|---|---|---|
| Go | `ticketera-go` | `50051` | `/app/data/eventos.json` | `nonroot` |
| Rust | `ticketera-rust` | `50052` | `/app/data/eventos.json` | `nonroot` |
| .NET Aspire 8 | `ticketera-dotnet` | `50053` | `/app/data/eventos.json` | `app` |
| Spring Boot | `ticketera-spring` | `50054` | `/app/data/eventos.json` | `nonroot` |

## Características de los runtimes para el análisis comparativo

* **.NET Aspire 8 (CLR + Tiered JIT + Server GC):** Requiere mayor memoria base que Go y Rust debido al runtime CLR y las estructuras de Kestrel, pero tras los 30 segundos de calentamiento el compilador JIT por niveles (Tiered Compilation + Dynamic PGO) optimiza las rutas calientes de serialización Protobuf y búsqueda en diccionario.
* **Spring Boot (JVM HotSpot + G1GC):** Presenta el mayor tiempo de arranque (cold start) y consumo base de RAM por la inicialización del contexto de Spring y la memoria del heap/metaspace de la JVM. Se configura con `spring.main.web-application-type=none` (sin servidor HTTP Tomcat embebido) y `-XX:MaxRAMPercentage=70.0` para evitar `OOMKilled` dentro del límite estricto de 512 MB durante ráfagas de 500 usuarios virtuales.

## Mediciones base locales (referencia)

| Servicio | Imagen | Tamaño | Tiempo hasta SERVING |
|---|---|---|---|
| .NET Aspire 8 | `ticketera-eventos-dotnet:1.0.0` | 344 MB | 2.18 s |
| Spring Boot | `ticketera-eventos-spring:1.0.0` | 374 MB | 7.27 s |