# ADR-08: Objetivo de latencia p95 para `ReservarAsiento` en la venta flash

- **Estado:** Aceptado (definido antes de ejecutar la prueba de carga)
- **Fecha:** 2026-12-18
- **Responsable:** Integrante 2 (Operación), coordinado con Integrante 1 (Aplicación) y Integrante 3 (Plataforma)

## Contexto

La Fase 2 exige ejecutar una prueba de venta flash con `k6` o `ghz` de al menos **500 usuarios virtuales durante 2 minutos** contra un evento de **1,000 asientos numerados** (Grupo 5 — estadio con asientos numerados, Saga orquestada), definir previamente el objetivo de latencia `p95` para la operación crítica `ReservarAsiento` y verificar posteriormente si se cumplió, con **cero sobreventa** como condición obligatoria.

Para evitar sesgo de red residencial, la prueba de carga se ejecutará desde dentro de la misma red del clúster `kubeadm` (p. ej., VM en la nube vía SSH si el clúster corre en GCP).

## Decisión

Se establecen los siguientes objetivos de rendimiento **antes de medir**:

| Métrica | Objetivo | Alcance / Criterio |
|---|---|---|
| `ReservarAsiento` **p95** | **`<= 300 ms`** | **SLO principal** durante 500 VUs × 2 min |
| `ReservarAsiento` p50 (referencia) | `<= 100 ms` | Latencia mediana esperada en estado estable |
| `ReservarAsiento` p99 (referencia) | `<= 800 ms` | Cola de contención bajo picos sobre los mismos asientos |
| Tasa de error técnico | `< 1%` | Excluye rechazos de negocio esperados (asiento ya reservado/vendido) |
| Integridad de inventario | **0 sobreventas** | Ningún asiento duplicado y total vendido `<= 1,000` (regla eliminatoria) |
| Elasticidad | HPA escala `> réplicas base` | Verificado en Grafana / `kubectl get hpa` durante la prueba |

### Presupuesto estimado de latencia para `p95 <= 300 ms`

1. Red interna + fachada gRPC hacia el monolito: `20–40 ms`
2. Validación de token JWT (Keycloak, caché de llaves JWKS): `5–10 ms`
3. Llamada interna gRPC monolito → `inventory`: `15–30 ms`
4. Transacción PostgreSQL con control de concurrencia por asiento + registro en Outbox: `60–150 ms`
5. Margen para encolamiento/GC/reprogramación en clúster `kubeadm` bajo 500 VUs: `40–70 ms`

## Consecuencias

- Los umbrales del script de `k6` validarán explícitamente `p(95)<300` en `ReservarAsiento`, separando errores de negocio (asiento ocupado) de fallas técnicas (`UNAVAILABLE`, `DEADLINE_EXCEEDED`, `INTERNAL`).
- Si en la primera corrida `p95` supera `300 ms`, se documentará honestamente el valor real y se identificará el cuello de botella (pool de conexiones PostgreSQL, límites CPU/RAM, réplicas HPA o contención de bloqueos) en el reporte de venta flash.
- La definición de `p95 <= 300 ms` no se altera después de medir.

## Resultados reales (pendiente de ejecución en Bloque B)

| Corrida | VUs / Duración | p50 | p95 | p99 | Errores técnicos | Asientos vendidos | Duplicados | HPA (min→max) | ¿Cumple objetivo? |
|---|---|---|---|---|---|---|---|---|---|
| 1 | 500 VUs / 2 min | Pendiente | Pendiente | Pendiente | Pendiente | Pendiente | Pendiente | Pendiente | Pendiente |

## Resultado de la medición (añadido después de medir; la decisión anterior no se modificó)
Corrida oficial 500 VUs × 2 min con un worker drenado a los 40 s (entorno `kind` local, k6 en la misma máquina): **p95 = 145 ms** (objetivo ≤ 300 ms, cumplido),
p50 = 69 ms, error técnico 0.05 %, 0 sobreventa, HPA 2 → 8 réplicas. Detalle y hallazgos previos (corridas con p95 de 0.8–1.1 s por CPU limitada en la BD) en `docs/reporte-venta-flash.md`.
