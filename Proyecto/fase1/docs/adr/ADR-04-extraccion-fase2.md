# ADR 04 – Módulos a extraer en la Fase 2

* **Estado:** Aceptado
* **Fecha:** 2026-12
* **Responsable:** Equipo completo

## Contexto

La arquitectura de la Fase 1 debe facilitar una evolución hacia servicios independientes. No todos los módulos tienen
la misma presión de escalamiento ni el mismo perfil de riesgo.

## Decisión

Se extraerán primero **Inventario** y **Pagos**:

1. **Inventario:** concentra la contención de asientos cuando se abre una venta y necesita escalar de forma
   independiente sin perder la garantía de cero sobreventa.
2. **Pagos:** contiene la integración futura con pasarelas externas, latencias variables, reintentos y datos que
   requieren un límite de seguridad propio.

La extracción conservará los puertos, eventos Avro, Outbox e idempotencia definidos en esta fase. La Saga y las
fronteras de datos no dependerán de lecturas directas entre esquemas.

## Consecuencias

* La extracción se puede hacer sin mover primero toda la lógica de negocio.
* Inventario podrá escalar horizontalmente en los picos de compra.
* Pagos podrá aislar fallos de proveedores externos.
* Será necesario convertir los puertos internos actuales en contratos gRPC o eventos entre servicios.
