# Guía de operación: Jenkins, demostraciones y troubleshooting

Los comandos se ejecutan en Git Bash desde la raíz del repositorio.

## Índice
1. [Preparar la computadora de la calificación](#1-preparar-la-computadora-de-la-calificación)
2. [Credenciales](#2-credenciales)
3. [Crear el Multibranch Pipeline](#3-crear-el-multibranch-pipeline)
4. [Las 4 demostraciones](#4-las-4-demostraciones)
5. [Rollback manual](#5-rollback-manual)
6. [Troubleshooting en vivo](#6-troubleshooting-en-vivo)

## 1. Preparar la computadora de la calificación

Requisitos: Docker Desktop con al menos 8 GB de RAM libres, `kind`, `kubectl` y `helm` 3. Para probar los servicios a mano, también `grpcurl`.

```bash
kind create cluster --name ticketera-cluster     # solo si aún no existe
kubectl config use-context kind-ticketera-cluster
./Practica5/scripts/preparar-infra.sh            # namespaces, RBAC y Jenkins
kubectl port-forward -n jenkins service/jenkins 8080:8080
```

Jenkins queda en <http://localhost:8080>. Usuario `admin`; la contraseña se lee así:

```bash
kubectl get secret -n jenkins jenkins -o jsonpath='{.data.jenkins-admin-password}' | base64 -d; echo
```

Comprobar que no haya plugins rotos (el resultado debe ser `0`):

```bash
kubectl logs -n jenkins jenkins-0 -c jenkins | grep -c "Failed Loading plugin"
```

La primera ejecución descarga las imágenes de las herramientas y tarda más. Conviene ejecutar el pipeline una vez antes de la calificación.

## 2. Credenciales

Se crean en **Manage Jenkins > Credentials > System > Global credentials > Add Credentials**. Los ID deben ser exactos.

| ID | Tipo | Contenido |
|---|---|---|
| `ghcr` | Username with password | Usuario de GitHub `Franciscoj04` y su token |
| `k8s-deployer-token` | Secret text | Token de la ServiceAccount `jenkins-deployer` |

**Token de GHCR.** Lo genera el dueño de la cuenta `Franciscoj04`, porque las imágenes se publican bajo ese usuario: GitHub > Settings > Developer settings > Personal access tokens > Tokens (classic), con el permiso `write:packages` y vencimiento corto. Se escribe directamente en Jenkins, no se envía por chat ni se guarda en archivos.

**Token del clúster.** Dura 30 días. Pertenece a cada clúster, así que hay que generarlo en la computadora de la calificación:

```bash
kubectl create token jenkins-deployer -n jenkins --duration=720h
```

**Paquetes públicos.** La primera publicación crea los paquetes como privados y el despliegue falla con `ImagePullBackOff` (403). Tras ese primer build, el dueño abre cada paquete (`ticketera-catalogo` y `ticketera-notificaciones`) en GitHub > Packages > Package settings > Change visibility > Public, y se vuelve a ejecutar el pipeline con `CONSTRUIR_TODO`. Solo se hace una vez.

## 3. Crear el Multibranch Pipeline

**New Item > Multibranch Pipeline**, nombre `ticketera`:

- **Branch Sources > Add source > Git**: Project Repository `https://github.com/Franciscoj04/GRUPO5_SOFTWARE_AVANZADO.git`, sin credenciales (el repositorio es público).
- **Behaviours**: *Discover branches* y *Filter by name (with regular expression)* con `main|develop|demo/.*`.
- **Build Configuration**: by Jenkinsfile, Script Path `Practica5/Jenkinsfile`.
- **Scan Multibranch Pipeline Triggers**: *Periodically if not otherwise run*, intervalo `1 minute`.

Una rama aparece cuando contiene `Practica5/Jenkinsfile`. Para `main`, eso ocurre tras el primer merge desde `develop`.

## 4. Las 4 demostraciones

Vigilar los ambientes en otra terminal:

```bash
kubectl get pods -A -w | grep -E "staging|produccion"
```

### 4.1 Un cambio en develop llega solo a staging
1. Cambiar, por ejemplo, un precio o evento en `services/catalogo/server.go` (el precio de `B-001` está en una prueba: usar `B-002`) y unirlo a `develop`.
2. En un minuto arranca el build. Solo se construye `catalogo`.
3. Comprobar que el tag es el hash corto del commit:

```bash
kubectl get deploy -n staging -o custom-columns=NOMBRE:.metadata.name,IMAGEN:.spec.template.spec.containers[0].image
```

### 4.2 Un merge a main llega a producción tras la aprobación
1. Unir `develop` a `main`.
2. El build se detiene en **Aprobar producción**. Mostrar que `produccion` aún no cambia.
3. Pulsar **Desplegar** y repetir el comando anterior con `-n produccion`.

### 4.3 Una prueba rota detiene el pipeline
1. Crear la rama `demo/prueba-rota` desde `develop` y cambiar el `25000` esperado en `services/catalogo/server_test.go`.
2. El build falla en **Pruebas unitarias**. Jenkins muestra la prueba en el reporte JUnit y las etapas de imagen y despliegue quedan omitidas.

### 4.4 Una imagen que no pasa el readiness probe se revierte sola
1. En `services/catalogo/main.go`, cambiar `newServer(cfg.forceUnhealthy)` por `newServer(true)` y unirlo a `develop`. Las pruebas pasan, porque crean el servidor directamente, pero la imagen siempre responde `NOT_SERVING`.
2. El pod nuevo queda en `0/1` y el anterior sigue atendiendo, por `maxUnavailable: 0`.
3. A los 4 minutos `--atomic` revierte y el build falla. La reversión aparece en el historial:

```bash
HELM_DRIVER=configmap helm history ticketera -n staging
```

4. Comprobar que producción sigue respondiendo:

```bash
kubectl port-forward -n produccion service/ticketera-catalogo 50051:50051
grpcurl -plaintext -d '{"service":""}' localhost:50051 grpc.health.v1.Health/Check
```

5. Deshacer el cambio con `git revert`.

## 5. Rollback manual

Las revisiones se guardan en ConfigMaps. Sin `HELM_DRIVER=configmap`, Helm responde que el release no existe.

```bash
export HELM_DRIVER=configmap
helm history ticketera -n produccion
helm rollback ticketera <REVISION> -n produccion --wait
helm history ticketera -n produccion     # aparece una revisión nueva: "Rollback to N"
```

El rollback no cambia Git. El siguiente despliegue desde `main` vuelve a aplicar lo que esté en la rama, así que después hay que revertir también el commit.

## 6. Troubleshooting en vivo

Primer paso siempre: abrir el **Console Output** del build y ver en qué etapa se detuvo.

### 6.1 Credencial borrada en Jenkins
- **Síntoma:** `Could not find credentials entry with ID 'ghcr'` en *Publicar imagen*, o `'k8s-deployer-token'` en el despliegue.
- **Explicación:** el Jenkinsfile solo guarda el ID. Al faltar la credencial, el paso falla antes de ejecutar nada, y el ambiente no cambia.
- **Corrección:** crearla de nuevo con el mismo ID (sección 2) y ejecutar otra vez el build.

### 6.2 Pod agente eliminado a mitad de una ejecución
- **Provocar:** `kubectl get pods -n jenkins` y `kubectl delete pod <pod> -n jenkins`.
- **Síntoma:** `<pod> seems to be removed or offline`, luego `Agent was removed`, y el build termina en `ABORTED`.
- **Explicación:** el espacio de trabajo vive en el pod y se pierde con él. El controlador y los ambientes siguen funcionando.
- **Corrección:** **Build Now** crea un pod nuevo. El cambio se vuelve a construir porque la comparación es contra el último build exitoso.
- **Si el pod se eliminó durante `helm upgrade`:** el release queda en `pending-upgrade` y el siguiente build falla con `another operation (install/upgrade/rollback) is in progress`. Se libera volviendo a la última revisión correcta:

```bash
export HELM_DRIVER=configmap
helm history ticketera -n staging
helm rollback ticketera <ULTIMA_REVISION_CORRECTA> -n staging --wait
```

  Si quedó en `pending-install`, no hay revisión anterior: `helm uninstall ticketera -n staging`.

### 6.3 Permisos retirados a la ServiceAccount
- **Síntoma:** `configmaps is forbidden: User "system:serviceaccount:jenkins:jenkins-deployer" cannot list resource...`.
- **Explicación:** el token es válido, pero el Role o el RoleBinding ya no autoriza la acción. Es autorización (403), no autenticación (401).
- **Diagnóstico y corrección:**

```bash
kubectl auth can-i create deployments.apps -n staging --as=system:serviceaccount:jenkins:jenkins-deployer
kubectl get role,rolebinding -n staging
kubectl apply -f Practica5/infra/rbac.yaml
```

- Si borraron la ServiceAccount, el token también queda inválido (`Unauthorized`). Además de aplicar `rbac.yaml`, hay que generar el token de nuevo y actualizar la credencial.

### 6.4 Tag de imagen inexistente en los values
- **Síntoma:** el pod nuevo queda en `ErrImagePull` o `ImagePullBackOff`, y Helm revierte al agotar los 4 minutos.
- **Explicación:** el tag del servicio construido lo impone el pipeline con `--set-string`, que tiene prioridad sobre los values. El tag erróneo solo afecta al servicio que no se construyó en ese build. Los pods anteriores siguen atendiendo.
- **Diagnóstico:** `kubectl describe pod <pod> -n staging`, sección *Events*.
- **Corrección:** quitar el tag erróneo del values y unir el cambio. El siguiente build vuelve a usar el último tag desplegado con éxito.

### 6.5 Jenkinsfile roto
- **Síntoma:** al inicio del build aparece la línea del error, por ejemplo `WorkflowScript: 127: Undefined section "agentt"`. No se crea ningún pod.
- **Explicación:** Jenkins valida el pipeline declarativo completo antes de ejecutar la primera etapa.
- **Corrección:** ir a la línea indicada y comparar con la última versión buena: `git diff <commit-bueno> -- Practica5/Jenkinsfile`. Corregir con un commit nuevo.
