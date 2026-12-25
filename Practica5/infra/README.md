# Infraestructura Jenkins y Helm — Integrante 2

## Componentes

- `namespaces.yaml`: namespaces `jenkins`, `staging` y `produccion`.
- `rbac.yaml`: cuentas de servicio y permisos namespaced.
- `jenkins/values.yaml`: configuración versionada del chart oficial `jenkins/jenkins` `5.15.26`.
- `helm/ticketera`: chart de servicios gRPC con ConfigMap, referencia a Secret, Service, Deployment, probes, recursos y `RollingUpdate`.
- `helm/ticketera/values-staging.yaml` y `values-produccion.yaml`: una réplica por servicio en staging y dos en producción, con configuración distinta.

El clúster kind existente se llama `ticketera-cluster` y su contexto es `kind-ticketera-cluster`. No se recrea el clúster para conservar los recursos de las prácticas anteriores.

## Preparar Kubernetes y Jenkins

Desde la raíz del repositorio:

```bash
./Practica5/scripts/preparar-infra.sh
```

El script crea namespaces y RBAC, instala Jenkins con el chart oficial y valida ambos values del chart de la ticketera. Para consultar el estado:

```bash
kubectl get pods -n jenkins
helm status jenkins -n jenkins
```

Acceso local a la interfaz:

```bash
kubectl port-forward -n jenkins service/jenkins 8080:8080
```

El chart oficial genera la clave de `admin` en un Secret de Kubernetes, no en el repositorio. Para leerla localmente al iniciar sesión:

```bash
kubectl get secret -n jenkins jenkins -o jsonpath='{.data.jenkins-admin-user}' | base64 -d; echo
kubectl get secret -n jenkins jenkins -o jsonpath='{.data.jenkins-admin-password}' | base64 -d; echo
```

## Credenciales y acceso

En Jenkins, crear una credencial global de tipo **Username with password** para GHCR con ID `ghcr`. Usar el usuario del registro y un token con permiso de publicación; no guardarlo en Git ni en `values.yaml`.

El acceso de despliegue se otorga al ServiceAccount `jenkins-deployer`, que usan los pods agentes y que solo puede modificar Deployments, Services y ConfigMaps en `staging` y `produccion`. El controlador usa `jenkins-controller`, limitado a administrar sus pods agentes en `jenkins`. Así no se copia un kubeconfig de administrador a Jenkins.

En el pod template del Jenkinsfile se debe usar `serviceAccount: 'jenkins-deployer'`; no usar la cuenta del controlador para desplegar.

Los ambientes pueden tener un Secret llamado `ticketera-service-token` con la clave `service-token` si la aplicación requiere un token real. La referencia es opcional por defecto para que el chart pueda renderizar sin secretos. Los valores del token se cargan directamente en Kubernetes fuera de Git.

Si las imágenes GHCR son privadas, crear un Secret de pull en cada namespace de aplicación y declarar su nombre en `imagePullSecrets` de los values del ambiente. Si los paquetes son públicos, no hace falta.

## Despliegue Helm desde Jenkins

La cuenta `jenkins-deployer` no puede leer Secrets de los ambientes. Configurar `HELM_DRIVER=configmap` al ejecutar Helm, para que Helm guarde sus revisiones en ConfigMaps:

```groovy
withEnv(['HELM_DRIVER=configmap']) {
  sh 'helm upgrade --install ticketera Practica5/helm/ticketera -n staging -f Practica5/helm/ticketera/values-staging.yaml --atomic --wait'
}
```

El values usa `ghcr.io/franciscoj04/ticketera-catalogo` y `ghcr.io/franciscoj04/ticketera-notificaciones`, siguiendo el propietario del repositorio. El pipeline debe pasar el tag corto del commit con `--set-string services.<servicio>.image.tag=$SHORT_SHA`; puede cambiar el repositorio con `--set-string services.<servicio>.image.repository=$IMAGE_REPOSITORY`. Los tags locales de ejemplo no son `latest`.

Para conservar el tag del servicio que no cambió, el pipeline debe desplegar con `--reuse-values`; en la primera instalación debe proporcionar tags válidos para ambos servicios.

## Verificación de permisos

```bash
kubectl auth can-i create deployments.apps -n staging --as=system:serviceaccount:jenkins:jenkins-deployer
kubectl auth can-i create deployments.apps -n produccion --as=system:serviceaccount:jenkins:jenkins-deployer
kubectl auth can-i get secrets -n produccion --as=system:serviceaccount:jenkins:jenkins-deployer
kubectl auth can-i create deployments.apps -n default --as=system:serviceaccount:jenkins:jenkins-deployer
```

Los resultados esperados son `yes`, `yes`, `no`, `no`.

## Validación del chart

```bash
./Practica5/scripts/validar-helm.sh
```

También se puede revisar el manifiesto renderizado con:

```bash
helm template ticketera Practica5/helm/ticketera -n staging -f Practica5/helm/ticketera/values-staging.yaml
```
