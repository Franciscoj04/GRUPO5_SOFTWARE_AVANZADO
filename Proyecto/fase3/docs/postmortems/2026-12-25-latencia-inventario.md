# Postmortem: latencia en Inventario

Formato sin culpables: describe el sistema, no a las personas. Fue un **ensayo**: el equipo inyectó la falla a propósito
en el clúster de GCP con `scripts/calificacion/gcp/latencia.sh`, con tráfico sintético. Horas de Guatemala (UTC-6).

| | |
|---|---|
| Fecha | 25/12/2026 |
| Duración de la falla | 2 min 18 s (12:42:04 a 12:44:22) |
| Servicio | Inventario |
| Efecto | Reservas lentas y órdenes fallidas |

## Resumen

Se agregaron 300 ms de retraso a la red de los dos pods de Inventario. El p95 de `ReservarAsiento` subió de 0.09 s a
más de 4 s y varias llamadas a `CrearOrden` fallaron. Se corrigió reemplazando los pods.

## Impacto

- p95 de reserva: de 0.09 s a 4.9 s (objetivo: 0.5 s).
- `CrearOrden` devolvió `Internal`; el registro del monolito muestra `DeadlineExceeded` al llamar a Inventario.
- Presupuesto del SLO de compra: de 100 % a agotado (−12 % a las 12:45). Del SLO de reserva: de 100 % a 40 %.
- El clúster llevaba menos de una hora con tráfico. Con tan pocas solicitudes, unos cuantos fallos agotan el 1 %.

## Cronología

| Hora | Qué pasó | Fuente |
|---|---|---|
| 12:42:04 | Empieza el retraso de 300 ms en los pods de Inventario | Salida del script |
| 12:42:39 | El detector marca la anomalía: 254 ms, score 6.17 (umbral 1.59) | Loki, `detector` |
| 12:42:45 | `AnomaliaLatencia` activa (41 s después del inicio) | Prometheus, `ALERTS` |
| 12:43:05 | Primer `DeadlineExceeded` registrado en el monolito | Loki, `monolito` |
| 12:43:45 | `LatenciaReservaAlta` pendiente | Prometheus |
| 12:44:02 | Se reinicia el despliegue de Inventario | Salida del script |
| 12:44:22 | Pods nuevos listos, sin retraso | `kubectl rollout status` |
| 12:44:45 | `LatenciaReservaAlta` activa, ya después de la corrección | Prometheus |

## Causa

`tc netem` agregó 300 ms a cada paquete que salía de los pods. Una reserva hace varias idas y vueltas a PostgreSQL y
Redis, así que el retraso se multiplica: las solicitudes tardaban cerca de 1.5 s y algunas más. El monolito espera a
Inventario con un tiempo límite; al vencerse, la orden falla.

## Qué funcionó

- El detector avisó 2 minutos antes que la alerta del SLO.
- El tiempo límite evitó que las órdenes quedaran esperando sin fin.
- El reemplazo de pods fue gradual y tardó 20 s.

## Qué no funcionó

- El error del monolito no llevaba `correlation_id`: no se podía ir de ese registro a su traza.
- `LatenciaReservaAlta` llegó después de la corrección, porque usa una ventana de 2 minutos más 1 de espera.
- Si la latencia se mantiene, el detector la aprende y deja de avisar: a las 12:43:44 ya clasificó 2,058 ms como normal.

## Acciones

| Acción | Responsable | Estado |
|---|---|---|
| Agregar `correlation_id` y `trace_id` a los errores internos de catálogo, órdenes e inventario | Integrante 3 | Hecho; desplegado por Jenkins (ejecución 5) |
| Automatizar diagnóstico y corrección (`latencia.sh`) | Integrante 3 | Hecho |
| No confiar solo en el detector: confirmar la recuperación con el p95 | Equipo | En el runbook |
| Reducir las idas a la base por reserva | Integrante 1 | Pendiente, fuera de esta entrega |
