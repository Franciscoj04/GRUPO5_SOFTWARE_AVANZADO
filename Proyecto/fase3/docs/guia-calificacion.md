# Guía de calificación

Sistema en línea: **https://34-41-161-200.sslip.io** · IP para el registro A: **34.41.161.200**

Todo se corre en **Git Bash**, desde `Proyecto/fase3`. Los scripts abren solos el túnel al clúster.
Requisitos: gcloud con sesión iniciada, kubectl, Helm, Terraform y Python. Docker Desktop no hace falta.

```bash
cd scripts/calificacion/gcp
```

Desde PowerShell, en esa misma carpeta: `& "C:\Program Files\Git\bin\bash.exe" ./accesos.sh` (cambiar el nombre del script).

## 1. Antes de la calificación (30 minutos antes)

| # | Comando | Resultado esperado |
|---|---|---|
| 1 | `./vm.sh corregir` | Enciende las VMs; 4 nodos `Ready` (unos 5 minutos) |
| 2 | `./dominio.sh DOMINIO` | Solo si el calificador ya creó el registro A |
| 3 | `./evento.sh` | Evento nuevo con 1,000 asientos |
| 4 | `./trafico.sh 10` | Llena los paneles y recupera el presupuesto de error |
| 5 | `./tls.sh respaldar` | Copia del certificado fuera del repositorio |
| 6 | `./discord.sh` | Llega un mensaje de prueba al canal |
| 7 | `./verificar.sh --drift` | Termina con **TODO BIEN** |
| 8 | `./accesos.sh` | URLs, usuarios y contraseñas. No mostrarlo en pantalla compartida |

Dejar abiertas: la web, Grafana (panel **Operación**), Jenkins, Discord y una terminal.

## 2. Prueba con el celular

Preparación: apagar el Wi-Fi y cualquier VPN; usar datos móviles. La contraseña de los tres usuarios sale con `./accesos.sh`.

**Comprar**

1. En Chrome o Safari abrir `https://34-41-161-200.sslip.io`. Debe verse el candado, sin advertencias.
2. Aparece el login de Keycloak. Entrar con `comprador1`.
3. En **Próximos eventos**, tocar **Ver asientos**.
4. Elegir la **Zona**, tocar un asiento y luego **Continuar al pago**.
5. En unos segundos aparece **Boleto listo** con el QR. Si dice que está en proceso, tocar **Actualizar estado**.
6. Tocar **Guardar boleto** o hacer una captura de pantalla.
7. Tocar **Salir**.

Evidencia de la prueba real: [prueba-celular.md](evidencias/prueba-celular.md).

**Validar en la entrada** (con un segundo teléfono es más fácil; si no, usar la imagen)

8. Entrar con `staff1`. Aparece **Validar boleto**.
9. Tocar **Escanear con cámara**, dar permiso y apuntar al QR del otro teléfono o de la computadora.
   Con un solo teléfono: **O selecciona una imagen del código** y elegir el boleto guardado.
10. Debe decir **ADMITIDO** con la orden y el asiento.
11. Escanear otra vez el mismo QR: debe decir **RECHAZADO · boleto ya usado**.

| Si pasa esto | Hacer esto |
|---|---|
| Advertencia de certificado | `./tls.sh diagnosticar` |
| "Invalid parameter: redirect_uri" | `./redirect.sh diagnosticar` |
| No carga | `./firewall.sh diagnosticar` y `./vm.sh diagnosticar` |
| La cámara no abre | Permisos del sitio en el navegador, o usar la imagen |
| "No quedan asientos" | `./evento.sh` y recargar |

## 3. Fallas que puede provocar el auxiliar

Cada script tiene tres pasos: `romper` (para ensayar), `diagnosticar` y `corregir`. En la calificación el auxiliar rompe;
ustedes corren `diagnosticar`, **explican lo que se ve** y corren `corregir`. Al final, `./verificar.sh`.

| Falla | Script | Qué se ve | Causa en una frase |
|---|---|---|---|
| VM apagada | `./vm.sh` | Nodo `NotReady`, alerta `NodoCaido` | La VM está `TERMINATED` |
| Secret de TLS borrado | `./tls.sh` | Certificado `TRAEFIK DEFAULT CERT` | El Ingress apunta a un Secret que no existe |
| URL de Keycloak cambiada | `./redirect.sh` | `Invalid parameter: redirect_uri` | El cliente no acepta la URL de la web |
| Latencia inyectada | `./latencia.sh` | p95 alto, alerta `AnomaliaLatencia` | Retraso en la red de los pods de Inventario |
| Drift del firewall | `./firewall.sh` | `https 000`; `terraform plan` muestra 1 cambio | Alguien cambió la regla a mano |

Otros casos posibles:

| Caso | Script | Qué demuestra |
|---|---|---|
| Muchos por el mismo asiento | `./sobreventa.sh 30` | Un solo ganador, cero sobreventa |
| Pagos caído | `./pagos.sh` | Kafka guarda el evento y la orden termina al volver |
| Despliegue malo | `./rollback.sh` | Los pods viejos siguen atendiendo; Helm revierte |
| QR falso o repetido | `./qr.sh` | Firma HMAC y un solo uso |
| Alerta a Discord | `./discord.sh` | La notificación llega |

### Resultados del ensayo (25/12/2026)

| Caso | Resultado |
|---|---|
| VM `cp-3` apagada | La compra siguió funcionando (7 s). `NodoCaido` en Discord. Nodo `Ready` 82 s después de `corregir` |
| Secret de TLS | Certificado nuevo en 30 s |
| URL de Keycloak | Login roto y restaurado; 7 s por paso |
| Latencia de 300 ms | `AnomaliaLatencia` a los 41 s; corregido en 20 s |
| Firewall | `https 000` y drift detectado; restaurado con Terraform |
| 30 solicitudes por un asiento | 1 ganador, 29 rechazos |
| Pagos caído | La orden esperó y se completó con un solo pago |
| Despliegue malo | Sin caída; `helm rollback` correcto |

### Detalles que conviene saber

- **VM:** con `cp-1`, `cp-2` o `cp-3` apagada, el clúster sigue porque etcd conserva mayoría. `worker-1` tiene las bases y
  Keycloak: sin ella no hay login ni compras hasta encenderla. Es un límite conocido.
- **TLS:** cert-manager lo reemite solo en unos 30 segundos. Let's Encrypt permite 5 certificados iguales por semana:
  ensayar este caso **una sola vez más** antes de la calificación. Si se agotan, `corregir` aplica el respaldo.
- **Keycloak:** reiniciarlo no corrige nada, porque la importación no toca un realm que ya existe.
- **Latencia:** si dura mucho, el detector la aprende como normal. Mirar la primera alerta y confirmar con el p95.
- **Firewall:** una regla **nueva** creada a mano no sale en `terraform plan`; `diagnosticar` lista todas para verla.

## 4. Demostrar la observabilidad

1. `./qr.sh` imprime el `correlation_id` y el `trace_id` de una compra.
2. Grafana → panel **Operación**: SLOs, presupuesto de error, nodos y Kafka.
3. **Explore → Loki**: `{namespace="aplicacion"} | correlation_id="PEGAR"`. Salen los tres servicios.
4. Abrir una línea → **Ver traza**. En Jaeger se ve la compra por gRPC y Kafka: monolito, inventory y payments.
5. Alertas: Discord y [runbook-alertas.md](runbook-alertas.md). SLOs: [slos.md](slos.md).
6. Incidente documentado: [postmortem](postmortems/2026-12-25-latencia-inventario.md).

## 5. Demostrar Jenkins

```bash
kubectl --kubeconfig ~/.kube/ticketera-gcp -n plataforma port-forward svc/jenkins 18080:8080
```

Abrir http://localhost:18080 → `ticketera-fase3`. Etapas: contratos, pruebas, publicación en Artifact Registry y Helm.
Para revertir: **Build with Parameters** → `ROLLBACK_RELEASE=payments`.
No lanzar un build completo durante otra demostración: comparte nodo con las bases y las vuelve lentas.

## 6. Demostrar la infraestructura

```bash
terraform -chdir=../../../infra/terraform plan      # "No changes"
terraform -chdir=../../../infra/terraform output
```

Diagrama: [gcp-infraestructura.mmd](diagrams/gcp-infraestructura.mmd). Instalación desde cero: [despliegue-gcp.md](despliegue-gcp.md).

## 7. Al terminar

```bash
terraform -chdir=../../../infra/terraform apply -var encendidas=false    # apaga las 4 VMs
```

## 8. Preguntas de observabilidad y operación

- **¿Por qué un SLO de 99 % y no 100 %?** El 1 % es el presupuesto de error: permite cambiar el sistema sin prometer perfección.
- **¿Qué es la velocidad de consumo?** Cuántas veces más rápido de lo permitido se gasta el presupuesto. A 14.4x, el de 7 días dura unas 12 horas.
- **¿Por qué dos ventanas en la alerta?** La larga confirma que el daño es real; la corta la apaga al recuperarse.
- **¿Métrica, log o traza?** La métrica dice que algo pasa, el log qué pasó y la traza en qué paso.
- **¿Cómo cruza la traza por Kafka?** El `traceparent` viaja en los encabezados del mensaje y se guarda en el outbox.
- **¿Por qué el `correlation_id` no es una etiqueta de Loki?** Cada valor crearía una serie; va como metadato estructurado.
- **¿Cómo publica Jenkins sin contraseña?** Usa la identidad de la VM para el registro y una ServiceAccount para Helm.
- **¿Cómo se administra sin IP pública en las VMs?** Por IAP, con la cuenta de Google. El celular no usa túnel: entra por el balanceador.

## 9. MLOps y Random Cut Forest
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

## 10. Aplicación
- ¿Por qué PKCE? El cliente es público y no puede guardar un secreto; el verifier impide canjear un código robado.
- ¿Para qué Envoy? Traduce gRPC-Web a gRPC y enruta por método (patrón Strangler).
- ¿Cómo es idempotente el QR? Firma HMAC más inserción con clave primaria y ON CONFLICT DO NOTHING.
- ¿Qué es el outbox? El evento se guarda en la misma transacción que el dato y luego se publica en Kafka.
- ¿Qué hace la Saga? Coordina reserva y pago con eventos y compensa si el pago falla.
- ¿Qué es el estado remoto de Terraform? El registro de recursos en un bucket compartido, para detectar diferencias.
- ¿Qué es un SLO y el presupuesto de error? Objetivo medible y el margen de fallo permitido por él.
