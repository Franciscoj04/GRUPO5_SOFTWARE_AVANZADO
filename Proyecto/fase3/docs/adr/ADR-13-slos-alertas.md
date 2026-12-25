# ADR-13: SLOs y estrategia de alertas

## Estado
Aceptado.

## Contexto
El equipo debe enterarse de una falla antes que los compradores, sin recibir avisos por ruido. Con poco tráfico,
una alerta por cada error interrumpe de más; un umbral fijo muy alto avisa tarde.

## Decisión
- Dos SLOs con ventana de 7 días: compra sin errores del sistema (99 %) y ReservarAsiento en 500 ms o menos (95 %).
- Un rechazo de negocio (asiento ocupado, dato inválido, sin permiso) cuenta como respuesta correcta.
- Alertas por velocidad de consumo del presupuesto con dos ventanas: 14.4x (1 h y 5 min) y 6x (6 h y 30 min).
- Alertas de causa para lo que un SLO no ve si no hay tráfico: servicio sin réplicas, nodo caído, lag de Kafka,
  certificado y detector de anomalías.
- Alertmanager notifica a Discord solo lo etiquetado `equipo=ticketera`; las reglas genéricas del chart quedan en
  Prometheus sin notificar. Si cae un nodo, se silencian los avisos que son su consecuencia.
- Dos réplicas de Prometheus y de Alertmanager en nodos distintos: apagar una VM no deja al equipo sin avisos.
- `correlation_id` y `trace_id` se guardan en Loki como metadato estructurado, no como etiqueta indexada.

## Alternativas descartadas
- Alertar por cada error o por un porcentaje fijo: ruido con poco tráfico y sin relación con el objetivo.
- Ventana de 30 días: el sistema vive menos que eso y obligaría a retener más métricas de las que cabe en disco.
- `correlation_id` como etiqueta indexada: crea un stream por compra y agota el límite de streams de Loki en una venta flash.
- Correo: requiere guardar credenciales SMTP; Discord solo necesita un webhook.

## Consecuencias
- Con muy poco tráfico, un solo error pesa mucho en la proporción. Se acepta y se explica en el runbook.
- Los contadores están dentro de cada servicio: si el monolito cae por completo, el SLO de compra no registra esos
  fallos. Lo cubre `ServicioCaido`.
- Loki, Grafana y Jaeger tienen una réplica; si cae su nodo se pierden las consultas, no los avisos.
