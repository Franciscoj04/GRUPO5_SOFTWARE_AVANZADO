# Implementaciones Go y Rust

## Alcance del integrante 1

Esta entrega cubre las actividades A01–A10 de la distribución:

| Actividad | Implementación |
|---|---|
| A01 | `proto/evento.proto` define `ObtenerEvento` y `ListarEventos`. |
| A02 | `data/eventos.json` contiene 1,000 eventos; los casos acordados están en `data/casos_validacion.json`. |
| A03–A04 | Go carga el catálogo en memoria, implementa ambos métodos y expone health check gRPC. |
| A05–A06 | Rust carga el mismo catálogo, implementa ambos métodos y expone health check gRPC. |
| A07 | Cada servicio tiene un Dockerfile multi-stage con imagen final distroless. |
| A08 | Las imágenes se ejecutan como usuario `nonroot` y llevan la versión `1.0.0`. |
| A09 | Se usan los mismos códigos gRPC, validaciones, orden y respuestas. |
| A10 | Este documento y el README documentan construcción, ejecución y características de los runtimes. |

## Versiones base

| Componente | Versión fijada |
|---|---|
| Go | 1.23 |
| gRPC y Protocol Buffers para Go | gRPC 1.69.2, protobuf 1.36.1 |
| Rust | 1.85 en la etapa de construcción |
| tonic / prost para Rust | tonic 0.12, prost 0.13 |
| Imagen final Go | `gcr.io/distroless/static-debian12:nonroot` |
| Imagen final Rust | `gcr.io/distroless/cc-debian12:nonroot` |

## Contrato

El paquete es `eventos.v1` y el servicio es `EventoService`.

| Operación | Entrada | Salida | Errores acordados |
|---|---|---|---|
| `ObtenerEvento` | `id` | `Evento` | `INVALID_ARGUMENT` si está vacío; `NOT_FOUND` si no existe |
| `ListarEventos` | mensaje vacío | 50 `Evento` y `total=50` | `FAILED_PRECONDITION` si el catálogo no tiene al menos 50 |

La respuesta de listado conserva el orden del archivo JSON. Esto evita que el
benchmark mida respuestas distintas por diferencias de orden entre lenguajes.

## Datos y validación

El servicio no usa base de datos. Al iniciar, lee el JSON completo y valida:

- exactamente 1,000 registros;
- IDs no vacíos y únicos;
- campos descriptivos obligatorios;
- fecha en formato RFC3339;
- precio mayor o igual a cero;
- capacidad mayor que cero.

Si una validación de carga falla, el proceso termina y no publica un servicio
parcial. Los casos funcionales mínimos están en
`data/casos_validacion.json`.

## Contenedores

Go usa `gcr.io/distroless/static-debian12:nonroot`, porque se compila con
`CGO_ENABLED=0`. Rust usa `gcr.io/distroless/cc-debian12:nonroot`, necesaria
para sus dependencias dinámicas de libc. Ambos Dockerfiles:

- compilan desde una etapa independiente;
- copian únicamente el binario, el health probe y el JSON a la imagen final;
- exponen un health check gRPC que consulta `SERVING`;
- ejecutan con el usuario sin privilegios;
- aceptan `APP_VERSION` y etiquetan la imagen con `1.0.0` por defecto.

## Diferencias esperadas para el reporte

Go compila a un binario nativo con runtime pequeño y sin JIT. Rust también
compila a código nativo y normalmente realiza más optimizaciones en tiempo de
compilación. Las mediciones reales de latencia, throughput, memoria, CPU,
arranque y tamaño de imagen deben obtenerse con la batería común de ghz/k6 del
integrante 3; este documento no inventa resultados de benchmark.

## Entrega al resto del equipo

El integrante 2 debe consumir únicamente:

```text
proto/evento.proto
data/eventos.json
```

El integrante 3 debe utilizar esos mismos archivos para generar las cargas y
comparar los cuatro servicios. Cualquier cambio al contrato o al JSON debe
coordinarse antes de medir y quedar registrado en la rama de integración.
