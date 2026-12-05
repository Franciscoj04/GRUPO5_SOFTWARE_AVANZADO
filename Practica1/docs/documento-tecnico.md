# Documento técnico

## Índice

- [Introducción](#introducción)
- [1. Alcance de Persona C](#1-alcance-de-persona-c)
- [2. Diagrama de secuencia: Authorization Code + PKCE](#2-diagrama-de-secuencia-authorization-code--pkce)
- [3. Diagrama de secuencia: Client Credentials](#3-diagrama-de-secuencia-client-credentials-reportes---catálogo)
- [4. Matriz de permisos](#4-matriz-de-permisos)
- [5. Matriz de decisiones técnicas](#5-matriz-de-decisiones-técnicas)
- [6. Guía de troubleshooting](#6-guía-de-troubleshooting)
- [7. Evidencias de pruebas](#7-evidencias-de-pruebas)
- [8. Conclusiones](#8-conclusiones)

## Introducción

La práctica implementa una ticketera protegida por Keycloak mediante OpenID
Connect, OAuth 2.0 y JWT. El Catálogo expone operaciones gRPC protegidas por
un interceptor, mientras que Reportes, escrito en TypeScript/Node.js, se
identifica como cliente confidencial y consulta al Catálogo usando Client
Credentials.

El objetivo de esta parte es demostrar autenticación entre servicios,
autorización centralizada por roles, reutilización segura del token y un
reporte agrupado por fecha, incluyendo pruebas y una guía para diagnosticar
fallas de configuración durante la evaluación.

## 1. Alcance de Persona C

Reportes está implementado en TypeScript/Node.js, mientras que Catálogo está
implementado en Go. Reportes no autentica usuarios finales ni emite JWT: usa el
cliente confidencial `reportes-service` y el flujo OAuth 2.0 Client Credentials
contra el realm `ticketera` de Keycloak.

Su endpoint es `GET /api/reportes/eventos-por-fecha`. El servicio pide a
Catálogo todos los eventos con `ListarEventos(incluir_cancelados=true)`, filtra
opcionalmente por `fecha=YYYY-MM-DD` y agrupa los resultados en `total`,
`activos` y `cancelados`.

### Componentes involucrados

| Componente | Tecnología | Responsabilidad |
|---|---|---|
| Keycloak | Keycloak 26 | Emite tokens OIDC, publica JWKS y administra clientes y roles |
| Catálogo | Go, gRPC | Valida JWT en un interceptor, aplica RBAC y consulta PostgreSQL |
| Reportes | TypeScript/Node.js | Obtiene el token de servicio, consulta Catálogo y resume eventos |
| Persistencia | PostgreSQL 16 | Almacena los eventos de la ticketera |
| Infraestructura | Docker Compose | Levanta los cuatro servicios con el realm importado |

### Responsabilidad de Persona C

La implementación de Persona C se concentra en `services/reportes/`. El
servicio no administra usuarios finales ni almacena contraseñas. Su identidad
es la del cliente confidencial `reportes-service`, configurado mediante
variables de entorno. La evidencia de autorización directa contra Catálogo se
encuentra en `tests/grpcurl/`; las capturas de Postman deben guardarse en
`docs/evidencias/`.

### Inicio del entorno

El flujo completo se inicia con un único comando desde `Practica1/`:

```bash
docker compose up -d
docker compose ps
```

La dependencia de servicios queda ordenada por healthchecks: PostgreSQL debe
estar disponible antes de Catálogo, y Catálogo y Keycloak deben estar saludables
antes de Reportes. Esto evita que Reportes intente pedir tokens o abrir el canal
gRPC mientras sus dependencias todavía están iniciando.

## 2. Diagrama de secuencia: Authorization Code + PKCE

El archivo fuente crudo está en
[`diagramas/flujo_pkce.mmd`](diagramas/flujo_pkce.mmd).

```mermaid
sequenceDiagram
    autonumber

    actor U as Usuario
    participant C as Cliente público<br/>(ticketera-web-cli / Postman)
    participant K as Keycloak<br/>(realm ticketera)
    participant G as Catálogo<br/>(gRPC)

    rect rgba(150, 120, 255, 0.12)
        Note right of C: 1. Preparar PKCE
        C->>C: Genera code_verifier aleatorio<br/>code_challenge = BASE64URL(SHA256(code_verifier))
    end

    rect rgba(100, 150, 255, 0.12)
        Note right of C: 2. Autenticar al usuario
        C->>K: GET /auth<br/>response_type=code, client_id, redirect_uri,<br/>code_challenge, code_challenge_method=S256, state
        K->>U: Muestra pantalla de login
        U->>K: Usuario y contraseña
        K-->>C: 302 a redirect_uri con code y state
    end

    rect rgba(80, 200, 120, 0.12)
        Note right of C: 3. Canjear el código por tokens
        C->>K: POST /token<br/>grant_type=authorization_code,<br/>code, redirect_uri y code_verifier
        K->>K: Verifica SHA256(code_verifier) == code_challenge
        K-->>C: access_token (JWT, 5 min, aud=servicio-catalogo)<br/>+ refresh_token
    end

    rect rgba(255, 170, 60, 0.15)
        Note right of C: 4. Llamar al Catálogo
        C->>G: gRPC<br/>authorization: Bearer access_token

        opt kid desconocido (rotación de llaves)
            G->>K: GET /protocol/openid-connect/certs (JWKS)
            K-->>G: Llaves públicas vigentes
        end

        G->>G: Valida firma, iss, aud y exp<br/>luego aplica RBAC por método

        alt Token inválido
            G-->>C: UNAUTHENTICATED (16)
        else Rol insuficiente
            G-->>C: PERMISSION_DENIED (7)
        else Autorizado
            G-->>C: Respuesta del RPC
        end
    end
```

El `code_verifier` nunca se envía en la primera redirección; el cliente solo
envía su `code_challenge`. Al canjear el código, Keycloak compara el verificador
recibido con el desafío original. Así, aunque alguien intercepte el código de
autorización, no puede canjearlo sin el secreto temporal que quedó en el cliente.

## 3. Diagrama de secuencia: Client Credentials (Reportes -> Catálogo)

El archivo fuente crudo está en
[`diagramas/flujo_client_credentials.mmd`](diagramas/flujo_client_credentials.mmd).

```mermaid
sequenceDiagram
    autonumber

    participant R as Reportes<br/>(TypeScript / Node.js)
    participant K as Keycloak<br/>(realm ticketera)
    participant G as Catálogo<br/>(Go, gRPC)
    participant P as PostgreSQL

    Note over R: GET /api/reportes/eventos-por-fecha

    rect rgba(100, 150, 255, 0.12)
        Note right of R: 1. Obtener access_token
        alt Sin token en caché o le quedan menos de 30 s
            R->>K: POST /token<br/>grant_type=client_credentials<br/>client_id=reportes-service + client_secret
            K-->>R: access_token (aud=catalogo-service, rol comprador)<br/>expires_in=300
            R->>R: Guarda token y hora de expiración en memoria
        else Token vigente
            R->>R: Reutiliza el token de la caché<br/>(log: "Reutilizando access_token")
        end
    end

    rect rgba(80, 200, 120, 0.12)
        Note right of R: 2. Consultar el catálogo
        R->>G: ListarEventos<br/>authorization: Bearer access_token<br/>deadline: 5 s
        G->>G: Interceptor valida firma (JWKS en caché),<br/>iss, aud, exp y rol
        G->>P: SELECT eventos<br/>(con el context de la llamada)
        P-->>G: Filas
        G-->>R: ListarEventosResponse
    end

    R->>R: Agrupa por fecha y cuenta<br/>activos y cancelados

    rect rgba(255, 170, 60, 0.15)
        opt El Catálogo responde UNAUTHENTICATED o PERMISSION_DENIED
            Note right of R: Reintento (una sola vez)
            R->>R: Invalida el token en caché
            R->>K: Solicita un token nuevo
            R->>G: Reintenta ListarEventos
        end
    end
```

El flujo aplicado por el código es:

1. La primera solicitud de reporte llega a Reportes.
2. `TokenCache` envía `grant_type=client_credentials` con autenticación HTTP
   Basic al endpoint de token de Keycloak.
3. Keycloak devuelve un access token firmado, con `aud=catalogo-service`,
   `exp` corto y el rol `comprador` de la cuenta de servicio.
4. Reportes guarda el token en memoria y lo reutiliza hasta 30 segundos antes
   de su expiración; el single-flight evita solicitudes duplicadas concurrentes.
5. Reportes invoca `ListarEventos` por gRPC con metadata
   `authorization: Bearer <token>` y deadline de 5 segundos.
6. El interceptor del Catálogo valida la firma con JWKS, `iss`, `aud` y `exp`,
   y luego verifica la matriz de roles.
7. Si Catálogo responde `UNAUTHENTICATED` o `PERMISSION_DENIED`, Reportes
   invalida la cache, obtiene un token nuevo y reintenta una sola vez. Un
   segundo rechazo se propaga para que el problema de configuración no quede
   oculto.

### Cache y concurrencia

`TokenCache` mantiene el token exclusivamente en memoria. La ventana de
renovación se configura con `REPORTES_TOKEN_SKEW_SECONDS=30`, por lo que un
token con `expires_in=300` se considera reutilizable mientras le queden más de
30 segundos. El mecanismo single-flight comparte la misma promesa entre
solicitudes concurrentes; de esta manera diez solicitudes simultáneas no
generan diez llamadas al endpoint de Keycloak.

Si Catálogo rechaza el token porque venció entre la lectura de la cache y la
llamada gRPC, Reportes invalida únicamente ese token, solicita uno nuevo y
reintenta una vez. No se implementa un ciclo infinito de reintentos, porque un
error persistente de audiencia o rol debe quedar visible para el diagnóstico.

### Contrato HTTP del reporte

El endpoint acepta una fecha opcional en formato ISO `YYYY-MM-DD`. La fecha se
valida antes de llamar al Catálogo. Si no se indica, se resumen todos los
eventos; si se indica una fecha sin eventos, se devuelve un resumen con
contadores en cero.

Ejemplo de respuesta para `fecha=2026-12-12`:

```json
{
  "fechaSolicitada": "2026-12-12",
  "totalEventos": 2,
  "resumenes": [
    {
      "fecha": "2026-12-12",
      "total": 2,
      "activos": 2,
      "cancelados": 0
    }
  ]
}
```

## 4. Matriz de permisos

Ver [`permisos.md`](permisos.md). La autorización se concentra en la matriz del
interceptor del Catálogo; los handlers no repiten comprobaciones de roles.

## 5. Matriz de decisiones técnicas

| Decisión | Alternativa | Motivo de la decisión | Consecuencia / mitigación |
|---|---|---|---|
| OpenID Connect sobre sesiones propias | Sesiones con cookie y estado en servidor | Keycloak centraliza autenticación, descubrimiento, JWKS, expiración y claims; los servicios no guardan contraseñas ni comparten sesiones | Los servicios deben validar el JWT y configurar correctamente `iss`, `aud` y JWKS |
| OpenID Connect sobre SAML | SAML 2.0 | El sistema es una API moderna y necesita OAuth 2.0, PKCE y Client Credentials; OIDC entrega tokens JSON fáciles de consumir desde gRPC | Para una integración empresarial SAML se necesitaría un broker; no es necesario para este laboratorio |
| JWT firmado para las llamadas internas | Sesión compartida o introspección en cada llamada | Catálogo puede validar localmente firma y claims con JWKS, sin una llamada a Keycloak por cada RPC | El JWT válido no se revoca instantáneamente; se usan vida corta de 5 minutos, renovación 30 segundos antes, cache JWKS con recarga por `kid` y reintento de token |
| `comprador` para la cuenta de servicio de Reportes | Dar `organizador` o `administrador` | Reportes solo necesita `ListarEventos`; se aplica mínimo privilegio | Si el rol se quita, Catálogo responde `PERMISSION_DENIED` y los logs muestran roles requeridos/recibidos |
| gRPC con deadline | Llamada sin límite | Evita dejar solicitudes y consultas PostgreSQL colgadas indefinidamente | Reportes usa 5 segundos y Catálogo traduce la cancelación a `DEADLINE_EXCEEDED` |

### Límite de revocación de un JWT sin estado

Un JWT ya emitido es autocontenido. Si se elimina un rol, se deshabilita una
cuenta o se revoca el cliente en Keycloak, Catálogo no puede saberlo solo a
partir de la firma hasta que el token expire. En este proyecto la ventana
máxima normal es la vida del access token (5 minutos); no se presenta como
revocación inmediata.

La mitigación elegida es: tokens de vida corta, no almacenar tokens en disco,
renovación anticipada en Reportes, autorización por roles en cada RPC, y
recarga de JWKS ante un `kid` nuevo. Si el negocio necesitara revocación
inmediata, habría que agregar introspección/denylist o un mecanismo de eventos
de revocación, aceptando latencia y estado adicional.

## 6. Guía de troubleshooting

### Orden de diagnóstico

```bash
cd Practica1
docker compose ps
docker compose logs --tail=100 keycloak catalogo reportes
curl -fsS http://localhost:8080/realms/ticketera/.well-known/openid-configuration
curl -fsS http://localhost:8081/healthz
```

Para comprobar el flujo completo:

```bash
curl -fsS http://localhost:8081/api/reportes/eventos-por-fecha?fecha=2026-12-12
```

### Matriz de diagnóstico

| Síntoma / log | Verificación | Causa probable | Corrección |
|---|---|---|---|
| Reportes no inicia: `falta ... REPORTES_CLIENT_SECRET` | `docker compose config` y `.env` | Secreto ausente o vacío | Definir el mismo secreto en `.env` y dejar que Compose lo inyecte |
| `invalid_client` al pedir token | Revisar `OIDC_TOKEN_URL`, client ID y secreto | Cliente confidencial o secreto no coincide con el export | Usar `reportes-service` y volver a importar el realm con el secreto correcto |
| Reportes devuelve 502 y log `UNAUTHENTICATED` | Decodificar solo claims del JWT y revisar log de Catálogo | `iss`, `aud`, `exp`, firma o token ausente | Confirmar issuer público, audiencia `catalogo-service` y hora del contenedor |
| Reportes devuelve 502 y log `PERMISSION_DENIED` | Revisar `realm_access.roles` | La cuenta de servicio perdió `comprador` | Asignar solo `comprador` al service account y volver a pedir token |
| `audiencia_incorrecta` en Catálogo | Comparar `aud` con `CATALOGO_AUDIENCE` | Falta el Audience Mapper o cambió su valor | Restaurar mapper `audience-catalogo-service` |
| Falla después de rotar la llave | Comparar `kid` del token con `/protocol/openid-connect/certs` | JWKS viejo o endpoint interno incorrecto | Revisar `OIDC_JWKS_URL`; el interceptor recarga cuando ve un `kid` desconocido |
| `DEADLINE_EXCEEDED` | Ver latencia de PostgreSQL y deadline | Catálogo o DB tardan más de 5 segundos | Revisar salud de PostgreSQL, índices y ajustar deadline solo si corresponde |
| `ECONNREFUSED catalogo:50051` | `docker compose ps catalogo` y logs | Catálogo aún no está healthy o dirección incorrecta | Esperar healthcheck o corregir `CATALOGO_GRPC_ADDR` |
| Reporte vacío para una fecha | Consultar `SELECT fecha, estado FROM eventos` | No hay eventos para esa fecha; no es un error de autenticación | Probar `2026-12-12` o crear un evento con rol organizador |

### Casos de prueba

Ejecutar `tests/grpcurl/casos-autorizacion.sh` para éxito, token ausente,
audiencia incorrecta y rol insuficiente. El caso de token vencido está probado
sin esperar cinco minutos en `services/catalogo/internal/auth/interceptor_test.go`;
el script acepta además un JWT Keycloak realmente vencido mediante
`TOKEN_VENCIDO`, porque editar el claim `exp` rompería la firma y probaría un
token inválido, no uno vencido.

## 7. Evidencias de pruebas

Las capturas se almacenan en `docs/evidencias/`. Se recomienda conservar una
captura por resultado importante y ocultar contraseñas, secretos de cliente y
el contenido completo de los JWT. El valor que debe demostrarse es el código de
respuesta, el mensaje de autorización o el resumen generado, no el secreto.

| Archivo que debe colocarse en `docs/evidencias/` | Evidencia esperada |
|---|---|
| `01-docker-compose-healthy.png` | `docker compose ps` con PostgreSQL, Keycloak, Catálogo y Reportes saludables |
| `02-keycloak-configuracion.png` | Realm `ticketera`, cliente `reportes-service` y roles configurados |
| `03-postman-token-client-credentials.png` | Solicitud de token con respuesta `200 OK`, sin mostrar el JWT completo |
| `04-postman-reporte-por-fecha.png` | Reporte `2026-12-12` con `totalEventos: 2` |
| `05-grpc-exito.png` | `ListarEventos` con respuesta `0 OK` y eventos |
| `06-grpc-sin-token.png` | `UNAUTHENTICATED` por ausencia de metadata `authorization` |
| `07-grpc-audiencia-incorrecta.png` | `UNAUTHENTICATED` y detalle de audiencia incorrecta |
| `08-grpc-rol-insuficiente.png` | `PERMISSION_DENIED` al ejecutar `CrearEvento` con rol comprador |
| `09-grpc-token-vencido.png` | `UNAUTHENTICATED` con detalle `token vencido` |
| `10-cache-token.png` | Logs con `Nuevo access_token obtenido` y `Reutilizando access_token` |


Las capturas disponibles se muestran en esta sección:

#### Estado del stack

<img src="evidencias/01-docker-compose-healthy.png" alt="Docker Compose saludable">

#### Client Credentials

<img src="evidencias/02-token-client-credentials.png" alt="Token Client Credentials">

#### Autorización gRPC

<img src="evidencias/05-grpc-exito.png" alt="gRPC exitoso">

<img src="evidencias/06-grpc-sin-token.png" alt="gRPC sin token">

<img src="evidencias/07-grpc-audiencia-incorrecta.png" alt="gRPC con audiencia incorrecta">

<img src="evidencias/08-grpc-rol-insuficiente.png" alt="gRPC con rol insuficiente">

<img src="evidencias/09-grpc-token-vencido.png" alt="gRPC con token vencido">

#### Caché de token

<img src="evidencias/10-cache-token.png" alt="Caché de access token">

#### Pruebas Go del Catálogo

<img src="evidencias/12-PrubasGo.png" alt="Pruebas Go del Catálogo">

La colección HTTP y el ambiente de Postman se exportan desde Postman Desktop.
Si la instalación no permite exportar la colección multiprotocolo que contiene
gRPC, las solicitudes pueden conservarse en el workspace, documentarse con
estas capturas y respaldarse con `tests/grpcurl/casos-autorizacion.sh`.

## 8. Conclusiones

La solución separa correctamente la identidad de la lógica de negocio: Keycloak
emite los tokens y el interceptor del Catálogo valida firma, emisor, audiencia,
expiración y rol antes de ejecutar cada RPC. Reportes aplica el principio de
mínimo privilegio, reutiliza el token de Client Credentials en memoria y lo
renueva antes de expirar o después de un rechazo de autorización.

La revocación de un JWT sin estado no es inmediata; por eso se eligió una vida
corta de cinco minutos, renovación anticipada, cache de JWKS y reintento
controlado. El stack completo se puede levantar con Docker Compose y los casos
de autorización quedan reproducibles con `grpcurl`. Las capturas organizadas en
`docs/evidencias/` permiten comprobar el funcionamiento sin exponer secretos,
y el historial de Git, el Pull Request y el tag de versión completan la
trazabilidad de la entrega.
