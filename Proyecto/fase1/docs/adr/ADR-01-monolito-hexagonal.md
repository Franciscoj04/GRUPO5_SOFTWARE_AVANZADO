# ADR 01 – Monolito modular con arquitectura hexagonal

* **Estado:** Aceptado
* **Fecha:** 2026-12
* **Responsable:** Equipo completo

## Contexto

La Fase 1 exige un solo despliegue que contenga Catálogo, Inventario, Órdenes, Pagos y Notificaciones. Al mismo
tiempo, la solución debe permitir extraer módulos en la Fase 2 sin reescribir las reglas de negocio.

## Decisión

Se implementa un **monolito modular en Go con arquitectura hexagonal**. Cada módulo separa:

* `domain`: entidades, estados y reglas de negocio.
* `app`: casos de uso, puertos y transacciones.
* `adapters`: gRPC, PostgreSQL, Kafka, Redis y jobs.

La composición de dependencias se concentra en `internal/bootstrap`. Los módulos usan esquemas independientes en
PostgreSQL y se comunican mediante puertos internos o eventos de dominio.

## Consecuencias

* El despliegue y la evaluación local son sencillos mediante Docker Compose.
* El dominio no depende de Kafka, PostgreSQL, Redis ni de gRPC.
* Inventario y Pagos pueden extraerse como servicios en la Fase 2.
* El monolito requiere disciplina para mantener las fronteras entre módulos.
