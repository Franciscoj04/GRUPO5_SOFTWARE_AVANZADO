# Reporte de Venta Flash — Ticketera Fase 2 (Grupo 5)

- **Dominio:** Estadio con asientos numerados (`22222222-2222-4222-8222-222222222222` — Concierto Flash Sale 1000)
- **Técnica:** Saga orquestada
- **Herramienta de carga:** `k6` (gRPC nativo, `fase2/tests/k6/venta_flash.js`)
- **Escenario:** `500 VUs` durante `2 minutos` contra `1,000` asientos numerados (`VIP` 100, `PLATEA` 300, `GENERAL` 600)
- **Origen de ejecución:** _(completar: VM interna GCP / nodo en misma red que kubeadm)_
- **Objetivo previo (`ADR-08`):** `ReservarAsiento p95 <= 300 ms`, tasa de error técnico `< 1%`, **0 sobreventa**

## 1. Resultados de `k6`
_(Pegar salida final de `k6` al ejecutar Bloque B)_

| Métrica | Resultado | Objetivo | Estado |
|---|---|---|---|
| `reservar_asiento_duration` p50 | Pendiente | <= 100 ms (ref.) | Pendiente |
| `reservar_asiento_duration` **p95** | Pendiente | **<= 300 ms** | Pendiente |
| `reservar_asiento_duration` p99 | Pendiente | <= 800 ms (ref.) | Pendiente |
| `technical_error_rate` | Pendiente | < 1% | Pendiente |
| `reservas_ok` / `seat_conflicts` / `ordenes_ok` | Pendiente | — | Pendiente |

## 2. Escalamiento HPA y capturas de Grafana
_(Pegar salida de `kubectl get hpa -n aplicacion` antes/durante/después y adjuntar capturas de `dashboard-tecnico` y `dashboard-negocio`)_

## 3. Verificación SQL de cero sobreventa
_(Pegar resultado de `fase2/tests/sql/verify_zero_oversell.sql`)_

- Reservas vivas duplicadas (`HAVING count(*) > 1`): **Pendiente (esperado: 0 filas)**
- Total comprometido/vendido (`<= 1,000`): **Pendiente**
- Órdenes activas duplicadas: **Pendiente (esperado: 0 filas)**
- Pagos duplicados por `orden_id` / `event_id`: **Pendiente (esperado: 0 filas)**