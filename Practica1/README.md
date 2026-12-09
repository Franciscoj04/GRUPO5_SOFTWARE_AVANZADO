# Ticketera - Grupo 5 (Software Avanzado)

Identidad con Keycloak (OIDC), Catalogo gRPC con validacion JWT y Reportes con Client Credentials.

## Estructura
- `proto/` contratos compartidos
- `keycloak/` export del realm `ticketera`
- `services/catalogo`, `services/reportes`
- `db/` esquema PostgreSQL
- `docs/` documento técnico, diagramas, matriz de permisos y evidencias
- `tests/grpcurl/` pruebas automatizadas de autorización
- `tests/postman/` colección HTTP y ambiente exportados desde Postman Desktop

## Uso
```
cp .env.example .env   # OBLIGATORIO: completar los valores vacios (contrasenas y secreto)
docker compose up
```

El Servicio de Reportes queda disponible en:

```text
GET http://localhost:8081/api/reportes/eventos-por-fecha
GET http://localhost:8081/api/reportes/eventos-por-fecha?fecha=2026-12-12
```

La implementación de Persona C está en `services/reportes/`; las pruebas de
autorización están en `tests/grpcurl/` y `tests/postman/`, mientras que la guía
técnica y las evidencias se encuentran en `docs/`.
