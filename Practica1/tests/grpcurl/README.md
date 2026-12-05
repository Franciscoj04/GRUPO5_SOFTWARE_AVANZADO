# Pruebas de autorización del Catálogo

El script requiere `curl`, `grpcurl` y `base64`. Se ejecuta con Keycloak,
PostgreSQL y Catálogo arriba:

```bash
cd Practica1
chmod +x tests/grpcurl/casos-autorizacion.sh
./tests/grpcurl/casos-autorizacion.sh
```

Valida:

1. llamada exitosa con el token Client Credentials de `reportes-service`;
2. llamada sin token (`UNAUTHENTICATED`);
3. token vencido (`UNAUTHENTICATED`) si se proporciona un JWT firmado ya
   vencido en `TOKEN_VENCIDO`;
4. audiencia incorrecta usando `ticketera-sin-audiencia`;
5. rol insuficiente usando `comprador1` contra `CrearEvento`.

El caso de token vencido también está automatizado sin esperar cinco minutos en
`services/catalogo/internal/auth/interceptor_test.go`; el script no fabrica un
JWT falso porque una modificación manual rompería su firma y probaría una causa
distinta.
