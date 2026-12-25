# Entrega del integrante 2: Aplicación, borde, QR y MLOps

## Alcance implementado

- Cliente React adaptable a móvil, autenticado con Keycloak mediante Authorization Code + PKCE S256.
- Compra de demostración: listar eventos, consultar asientos libres, reservar, crear la orden y mostrar/guardar el boleto QR.
- Vista de entrada para el rol `organizador-staff`: lectura del QR con cámara o imagen y respuesta de admisión/rechazo.
- Envoy convierte gRPC-Web a gRPC y dirige disponibilidad/reserva a Inventario; los demás métodos siguen en el monolito con el contrato compartido.
- Ingress de un solo origen para web, Keycloak y gRPC-Web, con TLS automatizado por cert-manager y Let's Encrypt.
- Detector Java Random Cut Forest, métricas Prometheus y registro de calibraciones y artefactos en MLflow.

## Orden de despliegue

El firewall de GCP debe permitir TCP 80 y 443 en el nodo que tiene la IP pública. El script `scripts/k8s/02b-edge-controllers.sh` instala cert-manager con sus CRDs y Traefik como DaemonSet con `hostPort`; así la IP estática de la VM sirve el tráfico sin crear un Google Cloud Load Balancer. La URL `PUBLIC_HOST` debe resolver a esa IP (por ejemplo, `34-12-56-78.sslip.io`). No uses Let's Encrypt de producción durante los ensayos: pasa `ISSUER=letsencrypt-staging`.

Antes de arrancar Keycloak por primera vez, fija sus URL públicas. El realm importa `${APP_URL}` y `${DEMO_PASSWORD}` al arrancar; el password se lee del Secret del namespace y no se guarda en el repositorio.

```bash
cd Proyecto/fase3
export PUBLIC_HOST=34-12-56-78.sslip.io
export LETSENCRYPT_EMAIL=equipo@example.com
export WEB_IMAGE_REPO=REGION-docker.pkg.dev/PROYECTO/REPO/ticketera-web
export DETECTOR_IMAGE_REPO=REGION-docker.pkg.dev/PROYECTO/REPO/ticketera-detector
export TAG=v3.0.0
export DEMO_PASSWORD='valor-local-no-subir-a-git'

./scripts/k8s/02b-edge-controllers.sh
# El script 00 también llama 03-edge-config.sh; si se siguen los pasos separados,
# ejecuta 03 antes de 05 para que Keycloak importe el redirect URI correcto.
./scripts/k8s/03-edge-config.sh
./scripts/k8s/04-secrets.sh
./scripts/k8s/05-datos.sh
```

Construye y publica las imágenes con el mecanismo del equipo. El contexto de la web es `Proyecto/fase3`; el detector se construye desde su directorio:

```bash
docker build -f web/Dockerfile -t "$WEB_IMAGE_REPO:$TAG" .
docker build -t "$DETECTOR_IMAGE_REPO:$TAG" services/anomaly-detector
```

Después de que los servicios de fase 2 estén desplegados en `aplicacion` y Envoy esté instalado en `plataforma`, ejecuta:

```bash
./scripts/k8s/15-integrante2.sh
kubectl -n plataforma get ingress,certificate,deploy/web
kubectl -n plataforma describe certificate ticketera-tls
```

El chart deja `letsencrypt-prod` como emisor predeterminado. Confirma primero el flujo con staging, cambia `ISSUER=letsencrypt-prod` y deja el sistema en línea con el host que se entregará para la evaluación. `15-integrante2.sh` comprueba que cert-manager, la clase de Ingress y la URL que Keycloak importó coincidan.

## Ejecución local

Desde `Proyecto/fase3`, con Docker activo y las variables requeridas definidas en `.env`:

```powershell
$c = "-p","fase3","--env-file",".env","-f","monolito/docker-compose.yml","-f","local/compose.fase3.yml","-f","local/compose.detector.yml"
docker compose @c up -d --build
cd web
npm ci
npm run dev
```

El cliente local usa `http://localhost:5173`, Keycloak `http://localhost:8080` y Envoy `http://localhost:8000`. La prueba automatizada del flujo de PKCE se ejecuta desde `Proyecto/fase3` con `DEMO_PASSWORD` definido:

```bash
python local/probar_pkce.py
```

## Calibrar y abrir MLflow

Con tráfico normal de compra activo, recolecta una muestra, registra el experimento y reinicia el detector para que cargue el CSV nuevo:

```bash
kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector capturar 180
kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector calibrar
kubectl -n aplicacion rollout restart deploy/detector
kubectl -n aplicacion rollout status deploy/detector
```

Abre MLflow con un túnel local:

```bash
kubectl -n aplicacion port-forward svc/mlflow 5000:5000
```

Luego visita `http://localhost:5000/#/experiments/1`. El experimento se llama `ticketera-rcf`; copia el ID de la ejecución real de la calibración final en [calibracion-rcf.md](calibracion-rcf.md). El CSV incluido en la imagen es un punto de partida reproducible; registra datos del clúster antes de reportar resultados de producción.

## Verificación funcional requerida

1. Abre `https://PUBLIC_HOST` desde un celular sin VPN; inicia sesión con un usuario `comprador`.
2. Lista un evento, abre disponibilidad, elige un asiento y completa el pago simulado.
3. Guarda o presenta el QR; ingresa como `organizador-staff` desde la vista de entrada.
4. El primer escaneo debe admitir el boleto. Repite el escaneo y confirma el rechazo `ALREADY_EXISTS`.
5. Consulta el experimento `ticketera-rcf` en MLflow y conserva su enlace/ID real para la entrega.

## Archivos de entrega

- Cliente móvil: `web/src/`.
- Borde y certificados: `helm/borde/`, `local/envoy.yaml` y `k8s/plataforma/envoy-facade.yaml`.
- Detector y despliegue: `services/anomaly-detector/`, `helm/detector/` y `local/compose.detector.yml`.
- Realm del cliente PKCE: `identity/realm-ticketera.json`.
- Diagrama C4 nivel 2 y fuente editable: `docs/diagrams/c4-nivel2-fase3.mmd`.
- Decisiones: [ADR 1, dominio y TLS](adr/ADR-11-dominio-tls.md), [ADR 2, puente gRPC](adr/ADR-12-puente-grpc.md) y [ADR 4, umbral del detector](adr/ADR-14-umbral-detector.md).
- Datos y parámetros de calibración: [calibracion-rcf.md](calibracion-rcf.md).

## Evidencia que requiere el clúster del equipo

No se incluye una URL pública ni una corrida de MLflow de GCP porque dependen de la IP, las credenciales y el clúster del equipo. Después del despliegue hay que reemplazar el ejemplo de `PUBLIC_HOST`, adjuntar la URL HTTPS funcional y pegar el ID de la ejecución final de MLflow. Los contratos `.proto` y `.avsc` existentes se consumen tal cual; este módulo no los reescribe.
