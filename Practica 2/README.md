# Práctica 2 — Integrante 1

Esta carpeta contiene la parte del integrante 1 de la práctica: el contrato y
los datos compartidos, además de las implementaciones gRPC en Go y Rust.

## Estructura

```text
proto/evento.proto                 Contrato gRPC único
data/eventos.json                  1,000 eventos compartidos
data/casos_validacion.json        Casos funcionales acordados
services/go/                       Servicio Go y Dockerfile distroless
services/rust/                     Servicio Rust y Dockerfile distroless
scripts/generate-go-proto.sh       Generación local del código Go
docs/go-rust.md                    Documentación técnica
```

## Contrato común

Ambos servicios implementan `eventos.v1.EventoService`:

- `ObtenerEvento`: recibe un ID y devuelve un evento.
- `ListarEventos`: devuelve los primeros 50 eventos en el orden del JSON.
- El health check gRPC responde `SERVING` para el servicio y para el servicio
  vacío usado por `grpc_health_probe`.

Las validaciones son iguales en los dos lenguajes: el JSON debe contener
exactamente 1,000 eventos, los IDs deben ser únicos, la fecha debe estar en
RFC3339, la capacidad debe ser positiva y el precio no puede ser negativo.

## Construcción de imágenes

Ejecutar desde esta carpeta:

```bash
cd "Practica 2"
docker build --build-arg APP_VERSION=1.0.0 \
  -f services/go/Dockerfile \
  -t ticketera-eventos-go:1.0.0 .

docker build --build-arg APP_VERSION=1.0.0 \
  -f services/rust/Dockerfile \
  -t ticketera-eventos-rust:1.0.0 .
```

Las imágenes finales usan una base distroless, no ejecutan como root y
contienen el JSON dentro de `/app/data/eventos.json`.

## Ejecución local

Para Go se necesita `protoc`, `protoc-gen-go` y `protoc-gen-go-grpc`:

```bash
./scripts/generate-go-proto.sh
cd services/go
EVENTOS_DATA="../../data/eventos.json" PORT=50051 go run ./cmd/eventos
```

Para Rust, `build.rs` genera automáticamente el código desde el mismo proto:

```bash
EVENTOS_DATA="$PWD/data/eventos.json" PORT=50052 \
  cargo run --manifest-path services/rust/Cargo.toml
```

Los puertos distintos permiten ejecutar ambos servicios en paralelo durante la
validación. La integración de Docker Compose puede cambiar los puertos, pero
debe conservar el mismo contrato, JSON y límites definidos por el equipo.

## Verificación con grpcurl

Con `grpcurl` instalado y el servicio Go ejecutándose:

```bash
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext localhost:50051 health.v1.Health/Check
grpcurl -plaintext -d '{"id":"evt-0001"}' \
  localhost:50051 eventos.v1.EventoService/ObtenerEvento
grpcurl -plaintext -d '{}' \
  localhost:50051 eventos.v1.EventoService/ListarEventos
```

Para Rust se usa el puerto `50052`. Los casos y códigos esperados están en
`data/casos_validacion.json`.
