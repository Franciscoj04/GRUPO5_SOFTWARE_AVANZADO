# ADR-11: Dominio público y TLS

## Estado
Aceptado. Pendiente de verificar en el clúster.

## Contexto
El sistema debe usarse desde un celular por internet con TLS, sin VPN ni túneles y sin costo de dominio.

## Decisión
Subdominio de sslip.io sobre la IP estática, Ingress con cert-manager y certificados de Let's Encrypt por HTTP-01.
Se valida primero con staging. Web, Keycloak y gRPC-Web comparten un solo host, separados por ruta.

## Alternativas descartadas
- Dominio comprado: tiene costo.
- Certificado autofirmado: el celular muestra advertencias.
- DNS-01: requiere controlar la zona DNS.

## Consecuencias
- Sin CORS en producción por ser un mismo origen.
- El puerto 80 debe permanecer abierto para la renovación.
- Se depende de la disponibilidad de sslip.io y de los límites de emisión de Let's Encrypt.
- Cambiar la IP cambia el host, el certificado y las URL de Keycloak.
