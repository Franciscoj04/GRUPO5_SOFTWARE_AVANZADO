# Colección de Postman

Archivos:
- `Ticketera Local.postman_environment.json`: ambiente con las URLs y los usuarios ya cargados.
- `Ticketera - Reportes y Calidad.postman_collection.json`: tokens y pruebas HTTP.

## Cómo usarla
1. `cp .env.example .env`, completa los valores y levanta todo: `docker compose up -d`.
2. En Postman: **Import** de los dos archivos y selecciona el ambiente **Ticketera Local**.
3. En el ambiente, reemplaza los valores que dicen `REEMPLAZAR` (secreto de Reportes y
   contraseñas de los usuarios de prueba) por los de tu `.env`.
   Postman no exporta los valores actuales, por eso los secretos no vienen en el archivo.
4. Ejecuta la carpeta **01 - Tokens** (cada solicitud guarda su token en una variable
   del ambiente) y luego **02 - Reportes HTTP**.

## Solicitudes de tokens
| Solicitud | Flujo | Variable que guarda |
|---|---|---|
| 01 Client Credentials (Reportes) | Client Credentials | `token_reportes` |
| 02 Token sin audiencia | Password (solo pruebas) | `token_sin_audiencia` |
| 03 / 04 / 05 comprador, organizador, administrador | Password (solo pruebas) | `token_comprador`, `token_organizador`, `token_admin` |
| 06 Authorization Code + PKCE | Authorization Code + PKCE (S256) | `token_pkce` (desde la pestaña Authorization, "Get New Access Token") |

Las solicitudes 03-05 usan el flujo password únicamente para obtener rápido un token por rol;
el flujo oficial de usuarios es el 06.

## Pruebas gRPC
Los casos de éxito, sin token, token vencido, audiencia incorrecta y rol insuficiente están
automatizados en `tests/grpcurl/casos-autorizacion.sh`. Si se quieren hacer desde Postman
(solicitudes gRPC), se usan `{{grpc_url}}`, el archivo `proto/catalogo.proto` y el header
`authorization: Bearer {{token_comprador}}` (o `{{token_admin}}`, `{{token_sin_audiencia}}`...).
