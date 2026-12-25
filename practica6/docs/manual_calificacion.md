# Manual para la calificación

Todos los comandos se ejecutan en **Git Bash**, desde la carpeta `practica6/`. En PowerShell no funcionan
(`read : The term 'read' is not recognized…`): ver [Abrir Git Bash](#abrir-git-bash).
En Linux o macOS, si sale `Permission denied`: `chmod +x scripts/*.sh scripts/calificacion/*.sh`.

## Índice
1. [Requisitos](#1-requisitos)
2. [Levantar todo desde cero](#2-levantar-todo-desde-cero)
3. [Tener todo listo (el día de la calificación)](#3-tener-todo-listo-el-día-de-la-calificación)
4. [Orden sugerido de la demostración](#4-orden-sugerido-de-la-demostración)
5. [Las seis fallas en vivo](#5-las-seis-fallas-en-vivo)
6. [Si algo no funciona](#6-si-algo-no-funciona)

## 1. Requisitos
- Docker Desktop encendido, con 8 GB de memoria o más.
- `kind`, `kubectl`, `helm` y `k6` instalados. En Windows: `winget install Kubernetes.kind Helm.Helm GrafanaLabs.k6`.
- Funciona con Helm 3 y Helm 4 (los scripts detectan la versión).
- Internet: la primera vez se descargan varias imágenes. **Hazlo el día anterior.**
- La URL del webhook de Discord: *Editar canal → Integraciones → Webhooks → Nuevo webhook → Copiar URL*.
  No la subas a Git.

## 2. Levantar todo desde cero
Con Docker Desktop encendido, sigue los pasos en orden y en la misma ventana.

### Abrir Git Bash
**1.** Abre Git Bash. Si estás en PowerShell, se abre ahí mismo con:

```powershell
& "C:\Program Files\Git\bin\bash.exe" --login -i
```

El indicador cambia a algo como `USER@... MINGW64 ... $`.

**2.** Entra a la carpeta, con la ruta donde clonaste el repositorio:

```bash
cd /c/ruta/al/repositorio/GRUPO5_SOFTWARE_AVANZADO/practica6
```

Repite los pasos 1 y 2 en cada terminal nueva.

### Crear el clúster (solo la primera vez)
**3.** Si el clúster ya existe, puedes omitir este paso:

```bash
./scripts/levantar_base.sh     # clúster kind, Kafka (Strimzi), Apicurio y Redis
```

### Configurar Discord y desplegar
**4.** Ejecuta esta línea sola, pega la URL del webhook con clic derecho (no se verá nada) y presiona Enter:

```bash
read -rsp "Webhook: " DISCORD_WEBHOOK_URL; export DISCORD_WEBHOOK_URL
```

**5.** Despliega en la misma ventana, porque la URL solo se recuerda ahí. Espera a que diga `Listo`:

```bash
./scripts/desplegar.sh         # Prometheus, Loki, Jaeger, Collector, Grafana y los 3 servicios
```

**6.** Espera 2 minutos para que Alertmanager cargue la URL y prueba Discord:

```bash
./scripts/calificacion/prueba-discord.sh
```

Debe decir `ENVIADA`, y en el canal debe aparecer `[FIRING] PruebaDeNotificacion`. Si dice `FALLÓ el envío`, la URL
está mal copiada, no hay internet o aún no se cargó: espera 1 minuto y repite.

La URL queda guardada en el clúster, no en Git: **hay que repetir los pasos 4 a 6 en cada PC**, y también para cambiarla.
Si el clúster tiene otro nombre, agrega `CLUSTER=nombre` antes de cada script.

## 3. Tener todo listo (el día de la calificación)
Abre tres terminales de Git Bash en `practica6/` ([pasos 1 y 2](#abrir-git-bash)) y ejecuta los comandos en este orden:

| Terminal | Comando | Para qué |
|---|---|---|
| A (dejar abierta) | `./scripts/calificacion/accesos.sh` | muestra la clave de Grafana y abre los puertos 3000 y 8081; se reconecta solo |
| B (dejar abierta) | `./scripts/calificacion/trafico.sh` | compras continuas durante 2 horas |
| C | `./scripts/calificacion/preparar.sh` | con 1 minuto de tráfico, revisa todo; debe terminar en `LISTO PARA CALIFICAR` |

Luego, en la terminal C:

```bash
./scripts/calificacion/prueba-discord.sh   # confirma que llega un mensaje al canal (unos 40 s)
./scripts/verificar_integrante3.sh         # traza única, logs, métricas y dashboards
```

En el navegador, inicia sesión en `http://localhost:3000` (usuario `admin`) y deja abiertos:
[Servicios RED](http://localhost:3000/d/p6-servicios-red), [Kubernetes](http://localhost:3000/d/p6-kubernetes) y
[Negocio](http://localhost:3000/d/p6-negocio).

Empieza el tráfico al menos 5 minutos antes, para que las gráficas tengan datos.

## 4. Orden sugerido de la demostración
Todos los scripts están en `scripts/calificacion/`.

| Qué pide el enunciado | Comando | Qué mostrar |
|---|---|---|
| Una compra es una sola traza (gRPC + Kafka) | `prueba-traza.sh` | abre el enlace *Traza* que imprime: 3 servicios en la misma traza |
| Correlación con un clic | el mismo enlace | en la traza, **Related logs**; en el enlace *Logs*, clic en una línea y **Ver traza** |
| Pago rechazado y métrica de negocio | `prueba-traza.sh rechazada` | `pagos.cobrar` en rojo, 3 intentos; panel *Pagos rechazados* |
| Dashboards como código | — | los tres dashboards y `dashboards/*-configmap.yaml` |
| Alerta de errores > 5 % durante 5 min | `prueba-alerta.sh errores` | tarda **6 a 7 min**; mensaje en Discord |
| Alerta de p95 | `prueba-alerta.sh latencia` | tarda unos 3 min |
| Alerta de pod reiniciándose | `prueba-alerta.sh reinicio` | tarda menos de 1 min |
| Volver a la normalidad tras una alerta | `prueba-alerta.sh corregir` | Discord avisa `RESOLVED` |
| Diagnóstico guiado (latencia en Inventario) | `diagnostico-guiado.sh` | recorre alerta → dashboard → traza → logs → corrección, con pausas |

`PodReiniciando` sigue activa 10 minutos después del reinicio: es la ventana de la regla.
Alertmanager no repite una misma alerta activa antes de 3 horas; para verla de nuevo, primero debe resolverse.

## 5. Las seis fallas en vivo
Cada script tiene tres acciones, para ensayar o para corregir lo que rompa el auxiliar:

```bash
./scripts/calificacion/falla1-servicemonitor.sh romper     # provoca la falla
./scripts/calificacion/falla1-servicemonitor.sh ver        # muestra los síntomas y la causa
./scripts/calificacion/falla1-servicemonitor.sh corregir   # la arregla
```

> En la calificación, la causa se busca **solo en Grafana**. Usa `ver` para ensayar y `corregir` después de
> explicar qué pasa. Conviene saber qué hace cada corrección: la última columna lo resume.

| Falla | Script | Dónde se ve en Grafana | Cómo se reconoce | Qué hace `corregir` |
|---|---|---|---|---|
| 1. Selector de un ServiceMonitor | `falla1-servicemonitor.sh … [servicio]` | Explore → Prometheus: `up{job=~"ordenes\|inventario\|pagos"}` | falta un target, pero sus logs siguen llegando | aplica `k8s/servicemonitors.yaml` |
| 2. Collector detenido | `falla2-collector.sh …` | dashboard Kubernetes, *Réplicas disponibles* | `otel-collector` en 0; no hay trazas de nadie | escala el Collector a 1 |
| 3. Endpoint OTLP cambiado | `falla3-otlp.sh … [servicio]` | Explore → Jaeger, y Loki: `{namespace="ticketera"} \|~ "OpenTelemetry\|Failed to export"` | a las trazas les falta **un** servicio; el Collector está bien | quita la variable y aplica el manifiesto |
| 4. Fuente de datos eliminada | `falla4-datasource.sh … [loki\|jaeger\|prometheus]` | Connections → Data sources | falta en la lista | aplica el ConfigMap (Prometheus: `helm upgrade`) |
| 5. Ruta de Alertmanager | `falla5-alertmanager.sh …` | Alerting: alerta en *Firing* que no llega a Discord | la política de notificación no lleva a `discord` | `helm upgrade` con los values del repositorio |
| 6. Falla escondida | `falla6-escondida.sh …` | Servicios RED, luego la traza y sus logs | sube el p95 o los errores de un servicio | quita las variables `FAULT_*` |

- `falla6-escondida.sh romper` elige el servicio y el tipo al azar y no los dice: sirve para practicar.
  `revelar` muestra la respuesta.
- Si el p95 sube en Órdenes **y** en Inventario, el origen es Inventario.
- Las fallas 1 y 5 tardan hasta 2 minutos en notarse o corregirse; los scripts esperan y avisan.
- Al romper la fuente de datos, Grafana se reinicia y hay que volver a iniciar sesión.

**Si no se sabe qué se rompió**, esto deja todo como está en el repositorio:

```bash
./scripts/calificacion/restaurar.sh && ./scripts/calificacion/preparar.sh
```

## 6. Si algo no funciona
| Síntoma | Solución |
|---|---|
| `The term 'read' (o 'export') is not recognized` | estás en PowerShell: [abre Git Bash](#abrir-git-bash) |
| `preparar.sh` dice `falta el webhook` | repite los pasos 4 a 6 de la [sección 2](#configurar-discord-y-desplegar) |
| `No responde el clúster` | enciende Docker Desktop y espera 1 o 2 minutos; el clúster vuelve solo |
| Tras reiniciar la PC, Pagos u Órdenes no arrancan | Kafka usa almacenamiento temporal y pudo perder datos. Espera a que esté `Ready` (`kubectl get kafka -n ticketera`) y ejecuta `restaurar.sh` |
| Paneles vacíos | revisa que `trafico.sh` siga corriendo y espera 1 minuto |
| `localhost:3000` u `8081` no abre | reinicia `accesos.sh`; otro programa puede estar usando el puerto |
| Discord no recibe | `prueba-discord.sh` dice si falla el webhook o la ruta |
| Una traza sale incompleta | espera 10 segundos y recarga: el Collector agrupa antes de enviar |
| `ImagePullBackOff` en un servicio | la imagen no se cargó en kind: ejecuta `desplegar.sh` otra vez |
| Empezar de nuevo | `kind delete cluster --name ticketera-cluster` y volver a la [sección 2](#2-levantar-todo-desde-cero) |
