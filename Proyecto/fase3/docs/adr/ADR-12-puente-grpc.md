# ADR-12: Puente gRPC para el navegador

## Estado
Aceptado.

## Contexto
El navegador no puede hablar gRPC nativo y los contratos de la Fase 2 no deben reescribirse.

## Decisión
Envoy con el filtro grpc_web. El cliente codifica los mensajes con el mismo archivo ticketera.proto.

## Alternativas descartadas
- Transcodificación JSON: requiere anotaciones google.api.http y un descriptor compilado.
- API REST propia: duplica el contrato y la autorización.
- Connect: obliga a cambiar los servidores o a mantener generación de código en el cliente.

## Consecuencias
- El contrato solo crece de forma aditiva (ValidarBoleto).
- El tráfico no es legible a simple vista en las herramientas del navegador.
- Solo llamadas unarias, que es lo que usa el sistema.
- CORS solo se necesita en desarrollo local.
