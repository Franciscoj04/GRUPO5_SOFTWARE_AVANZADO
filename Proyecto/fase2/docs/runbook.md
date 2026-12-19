# Runbook de Operación — Ticketera Fase 2 (Grupo 5)

Comandos de diagnóstico y remediación rápida para los escenarios clave de calificación (namespaces por defecto: `aplicacion`, `datos`, `plataforma`, `observabilidad`).
> Para reproducir y practicar estas fallas: `scripts/calificacion/falla.sh` (inyectar/restaurar), `diagnostico.sh` y `ensayo.sh`; ver `docs/manual-calificacion.md` sección 5.


---

## Falla 1: Pods de Pagos eliminados durante una venta

**Síntomas:** caída temporal en `payments_processed_total`, aumento en `kafka_consumergroup_lag{consumergroup="pagos-operacion"}` y órdenes temporalmente en `PENDIENTE_PAGO`.

**Diagnóstico:**
```bash
kubectl get pods -n aplicacion -l app.kubernetes.io/name=payments -o wide
kubectl describe deployment payments -n aplicacion | tail -n 25
kubectl logs -n aplicacion -l app.kubernetes.io/name=payments --tail=80
```

**Acción / Validación:**
1. El Deployment (`replicas >= 2`) recrea automáticamente los pods eliminados.
2. Verificar readiness y salud gRPC (`50054`) / HTTP (`8081`):
   ```bash
   kubectl rollout status deployment/payments -n aplicacion --timeout=120s
   ```
3. Confirmar en Grafana que el lag de `pagos-operacion` baja a `0` y en PostgreSQL (`payments_db`) que no hay cobros duplicados:
   ```sql
   SELECT orden_id, count(*) FROM payments.pagos GROUP BY orden_id HAVING count(*) > 1;
   ```

---

## Falla 2: Versión defectuosa desplegada con Helm (rollback)

**Síntomas:** pods en `CrashLoopBackOff`, `ImagePullBackOff` o probes fallando tras un despliegue; aumento de errores en Grafana.

**Diagnóstico:**
```bash
helm list -n aplicacion
helm history payments -n aplicacion
kubectl get pods -n aplicacion
kubectl describe pod <pod-fallando> -n aplicacion | tail -n 30
```

**Remediación (rollback inmediato):**
```bash
helm rollback payments 0 -n aplicacion --wait --timeout 5m
helm history payments -n aplicacion
kubectl rollout status deployment/payments -n aplicacion
```
*(Si se revierte desde Jenkins, ejecutar el pipeline pasando `ROLLBACK_RELEASE=payments` y `ROLLBACK_REVISION=0`.)*

---

## Falla 3: Latencia alta en servicio / Circuit Breaker abierto / Bulkhead saturado

**Síntomas:** `ReservarAsiento p95` por encima de `300 ms` en Grafana, logs del monolito mostrando `"circuit breaker abierto"` o errores gRPC `Unavailable` / `ResourceExhausted`.

**Diagnóstico:**
```bash
kubectl top pods -n aplicacion
kubectl get hpa -n aplicacion
kubectl logs -n aplicacion -l app.kubernetes.io/name=monolito --tail=100 | grep -E "circuit breaker|DEADLINE|ResourceExhausted"
kubectl logs -n aplicacion -l app.kubernetes.io/name=inventory --tail=100
```

**Remediación:**
1. Confirmar si el HPA ya está escalando réplicas; si está limitado por `maxReplicas` o CPU/RAM, revisar `kubectl describe hpa -n aplicacion`.
2. Verificar contención/bloqueos en PostgreSQL (`pg_stat_activity`) o si hubo inyección de latencia (`tc`/Chaos Mesh/Sidecar) y retirar la regla o revertir el manifiesto alterado.
3. Una vez restablecida la latencia (`< 900 ms` por intento), tras `10 s` de enfriamiento el circuito pasa a `half_open`, deja pasar una sonda y vuelve a `closed`. Confirmar recuperación en el dashboard técnico.

---

## Falla 4 (bonus): Broker de Kafka detenido / lag elevado

**Síntomas:** `payments_outbox_pending` en ascenso, `kafka_consumergroup_lag` creciendo y órdenes quedando en `PENDIENTE_PAGO`.

**Diagnóstico:**
```bash
kubectl get kafka,kafkanodepool,kafkatopic -n datos
kubectl get pods -n datos -l strimzi.io/cluster
kubectl logs -n aplicacion -l app.kubernetes.io/name=payments --tail=60 | grep -i "kafka"
```

**Remediación:**
1. Confirmar recuperación del pod broker (Strimzi lo reinicia automáticamente o verificar almacenamiento/PVC con `kubectl describe pod`).
2. Gracias a `platform.outbox` con `acks=all`, **no se pierde ningún evento**: al volver el broker, `OutboxRelay` retoma cada `200 ms` y `pagos-operacion` drena el backlog sin duplicar cobros.