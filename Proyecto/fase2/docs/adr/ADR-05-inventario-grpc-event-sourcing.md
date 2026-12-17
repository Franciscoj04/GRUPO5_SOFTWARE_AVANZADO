# ADR 05 — Extracción de Inventario, contrato gRPC y Event Sourcing

- **Estado:** Aceptado para implementación de Fase 2
- **Fecha:** 2026-12
- **Responsable:** Integrante 1; revisar interfaces con Operación y Plataforma

## Contexto

Fase 1 implementa Inventario como módulo hexagonal Go dentro del monolito. Reservar un asiento usa
un `UPDATE` condicional y publica eventos Avro mediante Outbox. En Fase 2 Inventario necesita
propiedad exclusiva de sus datos, disponibilidad para escalar réplicas y conservar el contrato que
usan los clientes de Fase 1. La variante técnica asignada requiere Event Sourcing y CQRS.

## Decisión

- Extraer Inventario como servicio Go y conservar su dominio, casos de uso y métodos del
  `TicketeraService` en el mismo `.proto`.
- Agregar un servicio gRPC interno `InventoryService` para las operaciones de Saga. Órdenes usa
  ese contrato para leer, confirmar y liberar reservas; no accede al esquema/base de Inventario.
- Guardar eventos versionados por agregado en `inventory.event_store`; mantener `asientos` y
  `reservas` como proyecciones CQRS reconstruibles. Escritura de evento, proyección y Outbox Avro
  son atómicas dentro de PostgreSQL.
- `evento_id` identifica una función programada concreta (fecha/hora), no la obra o serie.
  La unicidad de asiento incluye función, zona, fila y número; funciones distintas pueden repetir
  esa misma disposición de asientos.
- El monolito requiere `INVENTORY_GRPC_TARGET` y enruta RPC de Inventario al servicio; no conserva
  acceso local a las tablas de Inventario.
  La identidad JWT y correlación se propagan para los RPC públicos. Los RPC internos de Saga
  requieren un secreto compartido no versionado.

## Consecuencias

- Se mantiene compatibilidad de `TicketeraService`; los clientes existentes no necesitan cambiar.
- Las reservas siguen protegidas por `UPDATE ... WHERE estado='LIBRE'`, versión optimista,
  transacción y restricción única parcial; ningún lock en memoria es necesario entre réplicas.
- Hay que desplegar Inventario y su base propia antes de activar la ruta remota.
- El valor de `INVENTORY_INTERNAL_TOKEN` se configura como Secret en el clúster, nunca en Git.
- El contrato público existente se conserva para compatibilidad con los clientes de Fase 1.
