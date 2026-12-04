# Documento tecnico

## 1. Diagrama de secuencia: Authorization Code + PKCE
_TODO_

## 2. Diagrama de secuencia: Client Credentials (Reportes -> Catalogo)
_TODO_

## 3. Matriz de permisos
Ver [permisos.md](permisos.md).

## 4. Matriz de decisiones tecnicas
- Por que OpenID Connect frente a sesiones o SAML: _TODO_
- Limitacion del JWT sin estado frente a la revocacion y mitigacion: _TODO_

## 5. Guia de troubleshooting
| Sintoma | Donde mirar | Causa probable |
|---|---|---|
| UNAUTHENTICATED con token recien emitido | log del Catalogo (iss/aud) | issuer o audiencia distintos |
| UNAUTHENTICATED tras rotar llave | cache JWKS | no recarga con kid desconocido |
| PERMISSION_DENIED inesperado | claim realm_access.roles | rol quitado al usuario |
