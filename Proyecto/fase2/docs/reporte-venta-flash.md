# Reporte de Venta Flash — Ticketera Fase 2 (Grupo 5)

- **Dominio:** Estadio con asientos numerados — evento *Concierto Flash Sale 1000* (VIP 100, PLATEA 300, GENERAL 600).
- **Técnica:** Saga orquestada (Órdenes en el monolito) + Outbox/Kafka entre servicios.
- **Herramienta:** `k6` (gRPC nativo, `tests/k6/venta_flash.js`), **500 VUs × 2 min**, contra la fachada Envoy (`localhost:30080`) → Inventory/monolito.
- **Entorno:** clúster `kind` local (1 control-plane + 2 workers) en una sola PC, 16 GB de RAM para Docker; **k6 corre en la misma máquina**, así que las latencias son pesimistas respecto de un entorno con la carga fuera del clúster.
- **Corrida oficial:** `docs/evidencias/venta-flash-20261218-220210/` — se **drenó un worker (`ticketera-fase2-worker2`) a los 40 s** de carga (prueba de nodo del enunciado).
- **Objetivo previo (ADR-08):** `ReservarAsiento` p95 ≤ 300 ms, error técnico < 1 %, **0 sobreventa**.

## 1. Resultados de k6
| Métrica | Resultado | Objetivo | Estado |
|---|---|---|---|
| `ReservarAsiento` p50 | **69 ms** | ≤ 100 ms (ref.) | ✅ |
| `ReservarAsiento` **p95** | **145 ms** | **≤ 300 ms** | ✅ |
| `ReservarAsiento` p99 (Grafana) | ≈ 210–400 ms | ≤ 800 ms (ref.) | ✅ |
| Error técnico (`technical_error_rate`) | **0.05 %** (165 de 341,841) | < 1 % | ✅ |
| Iteraciones / throughput | 342,199 · ≈ 2,845 req/s | — | — |
| `reservas_ok` / `seat_conflicts` / `ordenes_ok` | 8,621 / 333,055 / 8,620 | — | — |
| Umbrales de k6 | código de salida **0** | — | ✅ |

`reservas_ok` supera 1,000 porque los asientos de pagos rechazados se **liberan por compensación** y vuelven a venderse; los 333 mil conflictos son compradores que intentan un asiento ya tomado (rechazo de negocio esperado, no error técnico).

## 2. Escalamiento HPA, drenaje y Grafana
- **HPA** (`kubectl -n aplicacion get hpa`, `venta-flash-*/00-antes.txt` y `99-despues.txt`): `inventory` 2 → **8** réplicas (CPU 106 % vs objetivo 60 %), `monolito` 2 → 4. Línea de tiempo en `hpa-timeline.txt`.
- **Drenaje de un worker durante la compra:** `drain.txt`. Los PDB mantuvieron ≥ 1 réplica por servicio; la venta no se detuvo (0.05 % de errores técnicos, todos transitorios). PostgreSQL/Redis/Keycloak viven en el otro nodo (`rol=datos`).
- Capturas: [`grafana-tecnico-venta-flash.png`](evidencias/grafana-tecnico-venta-flash.png) (latencias p50/p95/p99, tasa de peticiones, errores técnicos, réplicas/HPA, lag de Kafka, pagos en vuelo) y [`grafana-negocio-venta-flash.png`](evidencias/grafana-negocio-venta-flash.png) (asientos libres/reservados/vendidos, ventas y pagos por minuto).

## 3. Verificación de cero sobreventa (`verificacion-cero-sobreventa.txt`)
Esperando 45 s a que la Saga termine (pago → confirmación):
- Asientos del evento: **937 VENDIDO + 63 RESERVADO = 1,000 comprometidos ≤ 1,000** (los 63 son reservas activas sin orden, expiran a los 10 min). Resultado SQL: `OK`.
- Reservas vivas duplicadas por asiento (`HAVING count(*) > 1`): **0 filas**.
- Órdenes activas duplicadas por asiento: **0 filas**. Órdenes: 937 `COMPLETADA`, 230 `CANCELADA` (pago rechazado → compensación libera la reserva).
- Pagos duplicados por `orden_id` / `event_id`: **0 filas**.

## 4. Hallazgos durante las pruebas (y qué se cambió)
Las primeras corridas **no** cumplían; se documentan porque explican decisiones del repositorio:
| Corrida | p95 | Errores | Causa encontrada | Cambio |
|---|---|---|---|---|
| 1.ª (sin ajustes) | 1.09 s | 0.14 % | `postgres-inventory` saturado: **CPU limitada a 1.5** (1498m usados, apps al ~15 %) | límite de CPU a 4, `max_connections=300`, `shared_buffers=256MB`, `synchronous_commit=off` (`k8s/datos/postgres.yaml`) |
| con drenaje | 794 ms | **9.7 %** | clientes k6 sin **reconexión** tras caer el pod de Envoy drenado | reconexión en `venta_flash.js`; `preStop` de 8 s en los charts |
| tras lo anterior | 0.2 s | 0 % | **Saga rota**: el Outbox del monolito publicaba ~**1 evento/s** (`kafka-go` espera 1 s de `BatchTimeout` por mensaje); los pagos llegaban después del TTL de 10 min de la reserva → 0 vendidos, reservas expiradas | Outbox **por lotes** (monolito e inventory): `BatchTimeout` 10 ms, hasta 200 eventos por publicación, marca `SENT` solo tras la confirmación del broker (ADR-10) |
Estas correcciones convierten un resultado "rápido pero sin ventas reales" en una venta flash donde la Saga **completa** las compras.

## 5. Conclusión
Objetivos del ADR-08 **cumplidos** en este entorno, incluso drenando un nodo en pleno ataque, con cero sobreventa. Límites: k6 y el clúster comparten hardware; en un entorno con generador de carga externo se esperaría una latencia igual o menor. El monolito y la base de Inventario siguen siendo instancias únicas (ver limitaciones en `manual-calificacion.md`).
