# Runbook de alertas

Todas llegan a Discord. Preparación en cualquier terminal:

```bash
./scripts/gcp/tunel.sh                        # terminal aparte; si cp-1 está apagado: tunel.sh cp-2 us-central1-b
export KUBECONFIG=~/.kube/ticketera-gcp
kubectl get nodes; kubectl get pods -A | grep -vE 'Running|Completed'
```

Grafana: `https://HOST/grafana`, panel **Operación**. Clic en un punto de la gráfica → *Ver logs* → abrir una línea → *Ver traza*.

## PresupuestoErrorConsumoRapido
- **Significa:** la compra o la reserva fallan a un ritmo que agota el presupuesto semanal en horas. Hay compradores afectados ahora.
- **Qué hacer:**
  1. Ver en el panel qué SLO es y qué método y código crecen.
  2. Logs: `{namespace="aplicacion", level=~"ERROR|WARN"}`; copiar un `correlation_id` y seguir su traza.
  3. Si empezó con un despliegue: `helm history SERVICIO -n aplicacion` y `helm rollback SERVICIO -n aplicacion`.
  4. Si es SLO `reserva`, seguir con [LatenciaReservaAlta](#latenciareservaalta).

## PresupuestoErrorConsumoLento
- **Significa:** hay una degradación leve y constante.
- **Qué hacer:** los mismos pasos, sin urgencia; revisar reinicios, CPU y memoria de los nodos.

## PresupuestoErrorAgotado
- **Significa:** se incumplió el objetivo de los últimos 7 días.
- **Qué hacer:** detener despliegues que no corrijan la causa y escribir el postmortem.

## LatenciaReservaAlta
- **Significa:** el p95 de ReservarAsiento pasó de 500 ms.
- **Qué hacer:**
  1. Abrir una traza lenta en Jaeger (servicio `inventory`) y ver qué tramo ocupa el tiempo.
  2. `kubectl get networkchaos -A 2>/dev/null; kubectl top pods -A --sort-by=cpu | head`
  3. Revisar en la VM si hay retraso inyectado: `tc qdisc show | grep netem`.
  4. Base de datos: `kubectl -n datos logs postgres-inventory-0 --tail=50`.
  5. Quitar la causa (borrar el recurso de caos o `tc qdisc del dev INTERFAZ root`).

## AnomaliaLatencia
- **Significa:** el Random Cut Forest vio una latencia muy distinta a la normal. Suele llegar antes que el SLO.
- **Qué hacer:** igual que LatenciaReservaAlta. Si el tráfico normal cambió, recalibrar ([calibracion-rcf.md](calibracion-rcf.md)).
- **Ojo:** si la latencia se mantiene, el modelo la aprende y deja de avisar; que se apague no prueba que se corrigió.

## ServicioCaido
- **Significa:** un Deployment o StatefulSet no tiene réplicas listas.
- **Qué hacer:**
  1. `kubectl -n NS get pods -o wide` y `kubectl -n NS describe pod POD` (sección Events).
  2. `CrashLoopBackOff`: `kubectl -n NS logs POD --previous`. `Pending`: falta CPU/memoria o su nodo está apagado.
  3. Si es de `datos` o Keycloak, su volumen vive en `worker-1`: ver [NodoCaido](#nodocaido).

## NodoCaido
- **Significa:** una VM dejó de responder.
- **Qué hacer:**
  1. `gcloud compute instances list`
  2. `terraform plan` muestra la VM apagada como diferencia; `terraform apply` la enciende.
     Más rápido: `gcloud compute instances start NOMBRE --zone ZONA`.
  3. `kubectl get nodes -w` hasta ver `Ready`.
- **Impacto:** `worker-1` tiene PostgreSQL, Redis y Keycloak: sin él no hay login ni compras. Con cualquier otro nodo
  la venta sigue: el API, Kafka, Traefik y los servicios tienen réplicas.

## LagKafkaCreciente
- **Significa:** un consumidor no alcanza a procesar; los pagos o los boletos se retrasan.
- **Qué hacer:**
  1. Ver el grupo en el panel: `pagos-operacion` es payments; los demás son del monolito.
  2. `kubectl -n aplicacion logs deploy/payments --tail=100` y `kubectl -n datos get kafka,pods`.
  3. Si el consumidor está sano pero lento: `kubectl -n aplicacion scale deploy/payments --replicas=4`
     (hay 6 particiones: más de 6 consumidores no ayuda; el HPA puede volver a ajustarlo).
- No se pierden eventos: quedan en Kafka y los consumidores son idempotentes.

## CertificadoNoListo
- **Significa:** cert-manager no tiene un certificado válido; el celular mostrará un error de TLS.
- **Qué hacer:** `kubectl -n plataforma describe certificate ticketera-tls` y
  `kubectl -n plataforma get certificaterequest,order,challenge`. El puerto 80 debe estar abierto para la validación.
- Si el Secret se borró, se vuelve a emitir solo. Let's Encrypt permite 5 certificados iguales por semana: si se
  agotan, aplicar el respaldo (ver guía de calificación).

## PodReiniciando
- **Significa:** un contenedor se reinició más de 2 veces en 10 minutos.
- **Qué hacer:** `kubectl -n NS describe pod POD`. `OOMKilled`: subir el límite de memoria en su chart. Si falla la
  sonda, revisar primero la dependencia (base de datos, Kafka o Keycloak).
