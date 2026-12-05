# Servicio de Catalogo (gRPC, Go)

Contrato: `../../proto/catalogo.proto` (el codigo Go se genera en el build de Docker, carpeta `gen/` ignorada por git).

## Estructura
- `cmd/catalogo/main.go` arranque, health gRPC, `-healthcheck` para Docker
- `internal/auth/permissions.go` **matriz de permisos (unico lugar)**
- `internal/auth/interceptor.go` Bearer -> validacion -> rol
- `internal/auth/validator.go` firma RS256, `iss`, `aud`, `exp`
- `internal/auth/jwks.go` cache de llaves; recarga con `kid` desconocido (rotacion) o cada 10 min
- `internal/store` PostgreSQL (pgx); `internal/server` handlers

## Respuestas
| Situacion | Codigo gRPC |
|---|---|
| Sin token, vencido, firma/iss/aud invalidos | `UNAUTHENTICATED` |
| Rol insuficiente (o metodo fuera de la matriz) | `PERMISSION_DENIED` |
| Evento inexistente / ya cancelado | `NOT_FOUND` / `FAILED_PRECONDITION` |
| Datos invalidos | `INVALID_ARGUMENT` |
| Deadline del cliente agotado (la consulta SQL se cancela) | `DEADLINE_EXCEEDED` |

## Logs de troubleshooting
Cada rechazo registra `motivo=`: `token_ausente`, `token_vencido`, `audiencia_incorrecta`,
`emisor_incorrecto`, `firma_invalida`, `claim_requerido_ausente`, `rol_insuficiente`
(incluye `roles_token` y `roles_requeridos`).

## Pruebas
Unitarias (interceptor + rotacion de llave), sin necesitar Go local:
```
docker run --rm -v "$PWD/../..:/w" -w /w/services/catalogo golang:1.26-alpine sh -c \
 "apk add protobuf protobuf-dev && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6 && \
  go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1 && mkdir -p gen && \
  protoc -I ../../proto --go_out=gen --go_opt=module=ticketera/catalogo/gen \
  --go-grpc_out=gen --go-grpc_opt=module=ticketera/catalogo/gen ../../proto/catalogo.proto && go test ./..."
```
