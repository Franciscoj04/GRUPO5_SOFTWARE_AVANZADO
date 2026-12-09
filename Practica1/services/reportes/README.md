# Servicio de Reportes

Implementado en TypeScript/Node.js, distinto al Catálogo (Go). El servicio no
guarda usuarios ni emite tokens: obtiene el suyo desde Keycloak con
`client_credentials`, lo reutiliza hasta 30 segundos antes de expirar y llama
al Catálogo por gRPC.

## Endpoint HTTP

Con el stack arriba:

```text
GET http://localhost:8081/api/reportes/eventos-por-fecha
GET http://localhost:8081/api/reportes/eventos-por-fecha?fecha=2026-12-12
```

La respuesta contiene `totalEventos` y un arreglo `resumenes` con `total`,
`activos` y `cancelados` por cada fecha. Si se solicita una fecha sin eventos,
se devuelve esa fecha con contadores en cero. `/healthz` se usa para healthcheck.

## Seguridad y resiliencia

- El secreto solo se lee desde `REPORTES_CLIENT_SECRET`; nunca se registra.
- La cache es en memoria y tiene single-flight: solicitudes concurrentes no
  generan varios tokens.
- Catálogo recibe `authorization: Bearer <access_token>` y la llamada tiene un
  deadline configurable de 5 segundos.
- Ante `UNAUTHENTICATED` o `PERMISSION_DENIED`, se invalida la cache, se pide un
  token nuevo y se reintenta una sola vez. Si vuelve a fallar, se propaga el
  error y se revisan issuer, audiencia y rol.

## Variables

| Variable | Valor usado en Compose | Propósito |
|---|---|---|
| `OIDC_TOKEN_URL` | `http://keycloak:8080/realms/ticketera/protocol/openid-connect/token` | Endpoint de token |
| `REPORTES_CLIENT_ID` | `reportes-service` | Cliente confidencial |
| `REPORTES_CLIENT_SECRET` | `.env` | Secreto del cliente |
| `CATALOGO_GRPC_ADDR` | `catalogo:50051` | Dirección gRPC |
| `REPORTES_HTTP_PORT` | `8081` | Puerto HTTP |
| `REPORTES_TOKEN_SKEW_SECONDS` | `30` | Renovación anticipada |
| `CATALOGO_GRPC_DEADLINE_MS` | `5000` | Deadline de la llamada |

Para probar localmente:

```bash
npm ci
npm test
npm run build
# Para iniciar fuera de Docker, apunta al .proto compartido:
OIDC_TOKEN_URL=http://localhost:8080/realms/ticketera/protocol/openid-connect/token \
REPORTES_CLIENT_SECRET="<valor de REPORTES_CLIENT_SECRET en .env>" \
REPORTES_PROTO_PATH=../../proto/catalogo.proto \
CATALOGO_GRPC_ADDR=localhost:50051 \
npm run dev
```
