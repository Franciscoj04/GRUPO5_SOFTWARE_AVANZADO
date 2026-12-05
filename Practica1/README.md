# Ticketera - Grupo 5 (Software Avanzado)

Identidad con Keycloak (OIDC), Catalogo gRPC con validacion JWT y Reportes con Client Credentials.

## Estructura
- `proto/` contratos compartidos
- `keycloak/` export del realm `ticketera`
- `services/catalogo`, `services/reportes`
- `db/` esquema PostgreSQL
- `docs/` documento tecnico y matriz de permisos
- `tests/` grpcurl y Postman

## Uso
```
cp .env.example .env   # completar valores
docker compose up
```
