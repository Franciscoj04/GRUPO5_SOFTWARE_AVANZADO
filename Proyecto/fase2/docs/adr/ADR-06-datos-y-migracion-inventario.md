# ADR 06 — Base de datos propia y migración de Inventario

- **Estado:** Aceptado para el corte de Fase 2
- **Fecha:** 2026-12
- **Responsable:** Integrante 1; coordinar PostgreSQL/PVC con Plataforma

## Contexto

Fase 1 almacena Inventario en el esquema PostgreSQL `inventory` junto al resto de módulos. Al
extraerlo, ese esquema debe pertenecer exclusivamente al servicio y conservar los asientos,
reservas activas, idempotencia, expiración e historial.

## Decisión

Inventario usa una base PostgreSQL propia, sin claves foráneas ni consultas cruzadas hacia Catálogo,
Órdenes o Pagos. `evento_id` identifica una función programada concreta (fecha/hora), no la obra o
serie; por eso funciones distintas pueden repetir el mismo mapa de zona, fila y número de asiento.
El corte se realiza con
escrituras pausadas: drenar el Outbox de Inventario en el monolito, exportar/importar las tablas
`inventory.asientos` y `inventory.reservas`, crear snapshots iniciales en `event_store`, comparar
conteos e invariantes y finalmente cambiar el enrutamiento gRPC. No se mantienen dos escritores.

El código de Fase 1 y su base anterior se preservan hasta validar la compra completa. Antes de
habilitar escrituras nuevas, se puede abortar el corte y volver al despliegue de Fase 1. Después de
recibir escrituras en Inventario, volver a ese despliegue exige una migración inversa; no se permite
restaurar la ruta sin sincronizar los datos posteriores al corte.

## Consecuencias

- `scripts/migrate_fase1.sh` ejecuta la copia de datos y el seeding de snapshots.
- `tests/inventory_migration.sh` comprueba conteos y que no exista doble asiento/reserva activa.
- El equipo debe coordinar ventana de corte y respaldo con Plataforma.
- La base anterior no debe recibir nuevas escrituras después del cambio de ruta.
