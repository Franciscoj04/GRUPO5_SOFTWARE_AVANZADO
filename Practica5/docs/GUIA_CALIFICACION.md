# Guía para la calificación

Qué preparar, qué ejecutar en cada demostración y cómo responder a los fallos en vivo. Las explicaciones detalladas están en la [guía de operación](GUIA_OPERACION.md).

Todo se ejecuta en **Git Bash**. Para acortar los comandos, desde la raíz del repositorio:

```bash
cd Practica5/scripts/calificacion
```

Desde **PowerShell**, `bash` abre el de WSL y falla con `execvpe(/bin/bash) failed`. Para usar el de Git, ejecutar esto en cada terminal nueva:

```powershell
Set-Alias bash "C:\Program Files\Git\bin\bash.exe"
cd Practica5/scripts/calificacion
```

Los scripts trabajan sobre el clúster `ticketera-cluster`. Para usar otro: `export CLUSTER=nombre`.

## Índice
1. [Antes de la calificación](#1-antes-de-la-calificación)
2. [Agregar el token](#2-agregar-el-token)
3. [El día de la calificación](#3-el-día-de-la-calificación)
4. [Demostraciones](#4-demostraciones)
5. [Fallos en vivo](#5-fallos-en-vivo)
6. [Preguntas probables](#6-preguntas-probables)

## 1. Antes de la calificación

Hacerlo con al menos un día de margen, en la computadora que se usará.

- [ ] Instalar Docker Desktop, Git, `kind`, `kubectl` y **Helm 3** (no Helm 4).
- [ ] Clonar el repositorio con una cuenta que pueda hacer push.
- [ ] Apagar otros clústeres. Con varios encendidos la memoria no alcanza. `docker ps` los muestra; `docker stop <contenedor>` los detiene sin borrarlos.
- [ ] Apagar el Jenkins de cualquier otra computadora del grupo (`docker stop ticketera-cluster-control-plane`): los dos detectarían los mismos cambios y publicarían las mismas imágenes.
- [ ] Unir la rama del integrante 3 a `develop`. Sin `Practica5/Jenkinsfile` en la rama, Jenkins no la detecta.
- [ ] Preparar todo:

```bash
bash 01-preparar.sh        # clúster, namespaces, RBAC y Jenkins
bash 02-credenciales.sh    # pide el token de GHCR y genera el del clúster
bash 03-crear-job.sh       # Multibranch Pipeline con sondeo cada minuto
bash abrir-jenkins.sh      # muestra la contraseña y abre http://localhost:8080
```

- [ ] Esperar el primer build de `develop`. **Fallará al desplegar**, porque los paquetes de GHCR nacen privados.
- [ ] El dueño de `Franciscoj04` cambia `ticketera-catalogo` y `ticketera-notificaciones` a públicos: GitHub > Packages > paquete > Package settings > Change visibility.
- [ ] Repetir el build: `bash lanzar-build.sh develop todo`.
- [ ] Unir `develop` a `main` y aprobar, para que producción ya tenga una versión estable.
- [ ] Ejecutar las 4 demostraciones una vez y guardar las capturas en `docs/evidencias/`.
- [ ] Practicar los fallos de la sección 5. Los tres integrantes deben poder hacerlo.

## 2. Agregar el token

**Crear el token** (solo el dueño de `Franciscoj04`): GitHub > Settings > Developer settings > Personal access tokens > **Tokens (classic)** > Generate new token (classic). Marcar `write:packages` y un vencimiento posterior a la calificación. Copiarlo: GitHub lo muestra una sola vez.

**Guardarlo en Jenkins:**

```bash
bash 02-credenciales.sh ghcr
```

El script pide el usuario y el token. Al pegar el token no se ve nada en pantalla; es normal. Comprueba con GitHub que sea válido, que pertenezca al usuario y que tenga el permiso, y lo guarda en Jenkins Credentials.

También se puede hacer a mano, como en la [guía de operación](GUIA_OPERACION.md#2-credenciales).

> **Nunca** escribir el token en un archivo del repositorio, en un chat ni como parte de un comando. El repositorio es público. Si se filtra, revocarlo en GitHub de inmediato y crear otro.

Tener el token a mano durante la calificación, en un gestor de contraseñas: si el auxiliar borra la credencial `ghcr`, hay que volver a escribirlo.

## 3. El día de la calificación

Una hora antes:

```bash
bash 04-estado.sh          # todo debe salir [ok]
bash abrir-jenkins.sh      # dejar esta terminal abierta
```

Si se reinició la computadora, abrir Docker Desktop y esperar un par de minutos antes de revisar el estado. Lanzar un build de calentamiento (`bash lanzar-build.sh develop todo`) deja las imágenes de las herramientas descargadas.

Terminales recomendadas:
1. `abrir-jenkins.sh`
2. `sondear-produccion.sh`, que muestra que producción responde
3. Libre, para los demás comandos

## 4. Demostraciones

Los scripts que cambian código crean una rama nueva desde `develop`, muestran el cambio y piden confirmación antes de subirla. No tocan los archivos abiertos. Los PR los une otro integrante.

| Demostración | Comando | Qué debe verse |
|---|---|---|
| 1. `develop` llega a staging | `bash demo-1-staging.sh` y unir el PR | Solo se construye `catalogo`; staging queda con el nuevo tag |
| 2. `main` llega a producción | `bash demo-2-produccion.sh` y unir el PR | Espera en *Aprobar producción*; producción no cambia hasta pulsar **Desplegar** |
| 3. Prueba rota | `bash demo-3-prueba-rota.sh` | Falla en *Pruebas unitarias*; las demás etapas quedan omitidas |
| 4. Readiness fallido | `bash demo-4-readiness.sh` y unir el PR | Pod nuevo en `0/1`, *Rollback to N* a los 4 minutos, producción sigue en `SERVING` |

Orden recomendado: 1, 2, 3 y 4. Tras la demo 4, ejecutar `bash demo-4-readiness.sh arreglar` y unir el PR. **No unir a `main` con el fallo de la demo 4 puesto.**

Comprobar el resultado en cualquier momento con `bash 04-estado.sh`.

**Rollback manual:**

```bash
bash rollback-manual.sh staging        # muestra el historial y pregunta la revisión
bash rollback-manual.sh staging 3      # directo a la revisión 3
```

## 5. Fallos en vivo

Método para cualquier fallo: leer el **Console Output** del build, decir en voz alta qué etapa falló y por qué, corregir, relanzar con `lanzar-build.sh` y comprobar con `04-estado.sh`.

| Lo que hace el auxiliar | Mensaje en Jenkins | Corregir |
|---|---|---|
| Borra la credencial `ghcr` | `Could not find credentials entry with ID 'ghcr'` | `bash fallo-corregir.sh credencial ghcr` |
| Borra la credencial del clúster | `Could not find credentials entry with ID 'k8s-deployer-token'` | `bash fallo-corregir.sh credencial cluster` |
| Elimina el pod agente | `Agent was removed`, build `ABORTED` | `bash lanzar-build.sh develop` |
| Elimina el pod durante el despliegue | El build siguiente: `another operation (install/upgrade/rollback) is in progress` | `bash fallo-corregir.sh bloqueado staging` y relanzar |
| Quita permisos a la ServiceAccount | `configmaps is forbidden: User "system:serviceaccount:jenkins:jenkins-deployer"` | `bash fallo-corregir.sh permisos` y relanzar |
| Pone un tag inexistente en los values | Pod en `ImagePullBackOff`; Helm revierte a los 4 minutos | `bash fallo-corregir.sh tag` muestra la línea; quitarla y unir el cambio |
| Rompe el Jenkinsfile | `WorkflowScript: <línea>: ...` | `bash fallo-corregir.sh jenkinsfile` muestra la línea y la diferencia; corregir y unir |

El auxiliar puede pedir que se explique sin usar scripts. Los comandos equivalentes están en la [sección 6 de la guía de operación](GUIA_OPERACION.md#6-troubleshooting-en-vivo).

**Para practicar**, estos comandos provocan cada fallo y piden confirmación:

```bash
bash fallo-provocar.sh credencial                       # borra k8s-deployer-token
bash fallo-provocar.sh credencial ghcr                  # requiere volver a escribir el token
bash lanzar-build.sh develop todo && sleep 60 && bash fallo-provocar.sh pod
bash fallo-provocar.sh permisos
bash fallo-provocar.sh tag                              # se revierte solo en 1 minuto
bash fallo-provocar.sh jenkinsfile                      # en una rama demo/
```

Antes de subir un cambio en el Jenkinsfile, Jenkins puede validarlo: `bash validar-jenkinsfile.sh`.

## 6. Preguntas probables

**¿Por qué el hash del commit y no `latest`?** El hash dice qué código corre y permite volver a él. `latest` cambia de contenido sin cambiar de nombre, así que Kubernetes no detecta la actualización.

**¿Qué hacen `--wait` y `--atomic`?** `--wait` espera a que los pods estén Ready. `--atomic` vuelve a la revisión anterior si no lo logran a tiempo.

**Si ya existe `--atomic`, ¿por qué hay un rollback en el Jenkinsfile?** El smoke test corre cuando Helm ya terminó con éxito. Si falla ahí, `--atomic` ya no actúa.

**¿Diferencia entre readiness y liveness?** Readiness decide si el pod recibe tráfico. Liveness decide si hay que reiniciarlo.

**¿Por qué producción no se cae durante un despliegue malo?** Con `maxUnavailable: 0`, los pods anteriores no se retiran hasta que los nuevos estén Ready.

**¿Por qué Kaniko?** Construye la imagen dentro de un contenedor sin Docker daemon, así el pod no necesita privilegios sobre el nodo.

**¿Por qué Trivy corre antes de publicar?** Una imagen con vulnerabilidades críticas nunca llega al registro. Kaniko la deja en un archivo, Trivy lo revisa y crane publica ese mismo archivo.

**¿Cómo sabe qué servicio construir?** Compara cada carpeta con el último build exitoso de la rama. Si un build falla, su cambio entra en el siguiente.

**¿Qué puede hacer Jenkins en el clúster?** Con `jenkins-deployer`, desplegar solo en `staging` y `produccion`. No puede leer Secrets; por eso Helm guarda sus revisiones en ConfigMaps. El controlador usa otra cuenta, limitada a los pods del namespace `jenkins`.

**¿Dónde están los secretos?** En Jenkins Credentials. El Jenkinsfile solo contiene sus ID, y Jenkins oculta los valores en los logs.

**¿Por qué dos pods agentes?** El de CI ejecuta el código y las pruebas; el de CD recibe el token del clúster. Además, la espera de aprobación no ocupa ningún pod.

**¿Qué pasa si nadie aprueba?** A las 4 horas el build se aborta y producción queda igual.
