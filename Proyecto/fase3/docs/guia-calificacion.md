# Guía de calificación

Reemplazar HOST. Antes de ensayar, respaldar el certificado (contiene la llave privada: no subirlo a Git):

    kubectl -n plataforma get secret ticketera-tls -o yaml > ../ticketera-tls.respaldo.yaml

## 1. Secret TLS borrado
- Síntoma: el navegador muestra error de certificado.
- Diagnóstico: `kubectl -n plataforma get secret ticketera-tls`, `kubectl -n plataforma get certificate,certificaterequest,order,challenge`, `kubectl -n plataforma describe certificate ticketera-tls`.
- Causa: el Ingress referencia un Secret que no existe.
- Corrección: cert-manager lo vuelve a emitir solo. Si tarda, revisar `kubectl -n cert-manager logs deploy/cert-manager --tail=50` o aplicar el respaldo.
- Cuidado: Let's Encrypt limita los certificados repetidos por semana (5). Ensayar con staging.

## 2. Redirect URI cambiada
- Síntoma: Keycloak muestra "Invalid parameter: redirect_uri".
- Diagnóstico: comparar el parámetro redirect_uri de la barra de direcciones con el cliente ticketera-web; `kubectl -n plataforma logs keycloak-0 --tail=50`.
- Corrección: https://HOST/auth/admin, realm ticketera, Clients, ticketera-web, Valid redirect URIs = https://HOST/*.
- Reiniciar Keycloak no la corrige: la importación omite un realm que ya existe.

## 3. Latencia inyectada
- Diagnóstico: `kubectl -n aplicacion logs deploy/detector --since=5m`, panel p95 en Grafana, `kubectl get networkchaos -A`, `kubectl -n aplicacion get pods -o wide`.
- En Loki: `{namespace="aplicacion"} |= "anomalia detectada"`.
- Causa: retraso de red o CPU en Inventario o en su base de datos.
- Corrección: eliminar el recurso de caos (`kubectl delete networkchaos NOMBRE -n NS`) o reiniciar `kubectl -n aplicacion rollout restart deploy/inventory`.
- Explicar: si se mantiene, el modelo la aprende como normal; revisar las primeras alertas.

## 4. Máquina virtual apagada
- Diagnóstico: `kubectl get nodes`, `gcloud compute instances list`, `kubectl get pods -A -o wide`.
- Corrección: `gcloud compute instances start NOMBRE --zone ZONA`, luego `kubectl get nodes -w`.
- Riesgo conocido: Keycloak tiene una réplica con volumen fijo a un nodo; si ese nodo cae, no hay inicio de sesión.

## 5. Drift de firewall
- Diagnóstico: `terraform plan -detailed-exitcode` (código 2 indica diferencias).
- Causa: cambio manual fuera del estado de Terraform.
- Corrección: revisar el plan y `terraform apply`. Una regla creada a mano y no administrada no aparece: revisar `gcloud compute firewall-rules list`.

## MLOps y Random Cut Forest
- ¿Qué es RCF? Conjunto de árboles que cortan el espacio al azar, con más probabilidad en las dimensiones de mayor rango. Un punto que se aísla o altera mucho el árbol es anómalo. No requiere etiquetas.
- ¿Diferencia con Isolation Forest? RCF se actualiza en flujo insertando y retirando puntos; Isolation Forest suele entrenarse por lotes.
- ¿Qué es el score? Mide cuánto aumenta la complejidad del modelo al incluir el punto; se promedia entre árboles. Cerca de 1 es normal.
- ¿Qué es el shingle? Ventana de valores consecutivos tratada como un punto (aquí 4); capta la forma de la serie.
- ¿Para qué el tamaño de muestra? Cuántos puntos recuerda cada árbol (256). Se renueva con muestreo de reservorio con decaimiento temporal.
- ¿Más árboles? Score más estable a cambio de CPU y memoria (usamos 50).
- ¿Cómo se eligió el umbral? Ver calibracion-rcf.md: p99 del score normal con margen, más un piso de latencia.
- ¿Para qué MLflow? Registrar parámetros, métricas y datos de cada calibración para reproducirla y compararla.
- ¿Qué es drift de datos? El tráfico normal cambia y el umbral deja de servir; se recalibra.
- ¿Falsos positivos y negativos? Bajar el umbral detecta más y alarma de más; subirlo hace lo contrario.

## Capas
- ¿Por qué PKCE? El cliente es público y no puede guardar un secreto; el verifier impide canjear un código robado.
- ¿Para qué Envoy? Traduce gRPC-Web a gRPC y enruta por método (patrón Strangler).
- ¿Cómo es idempotente el QR? Firma HMAC más inserción con clave primaria y ON CONFLICT DO NOTHING.
- ¿Qué es el outbox? El evento se guarda en la misma transacción que el dato y luego se publica en Kafka.
- ¿Qué hace la Saga? Coordina reserva y pago con eventos y compensa si el pago falla.
- ¿Qué es el estado remoto de Terraform? El registro de recursos en un bucket compartido, para detectar diferencias.
- ¿Qué es un SLO y el presupuesto de error? Objetivo medible y el margen de fallo permitido por él.
