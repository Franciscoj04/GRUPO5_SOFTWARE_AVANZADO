# Práctica 5: entrega continua de la ticketera con Jenkins, Helm y Kubernetes

Software Avanzado, Grupo 5. Vacaciones de Diciembre 2026.

## Índice
1. [Introducción](#1-introducción)
2. [Servicios](#2-servicios)
3. [Diagrama del pipeline](#3-diagrama-del-pipeline)
4. [Diagrama de despliegue](#4-diagrama-de-despliegue)
5. [Decisiones técnicas](#5-decisiones-técnicas)
6. [Seguridad](#6-seguridad)
7. [Evidencia de las demostraciones](#7-evidencia-de-las-demostraciones)
8. [Conclusiones](#8-conclusiones)

La instalación, las credenciales, el rollback manual y el troubleshooting están en la [guía de operación](GUIA_OPERACION.md). La preparación y los scripts para la evaluación, en la [guía para la calificación](GUIA_CALIFICACION.md).

## 1. Introducción

Cada cambio en los servicios de la ticketera sigue el mismo camino: compilación, pruebas, imagen, escaneo y despliegue con Helm. Todo el flujo está en [`Practica5/Jenkinsfile`](../Jenkinsfile) y se ejecuta en pods temporales de Kubernetes. `develop` llega a staging sin intervención; `main` llega a producción solo con aprobación. Si un despliegue falla, el ambiente vuelve a su revisión anterior.

## 2. Servicios

| Servicio | Lenguaje | Puerto gRPC | Unitarias | Integración |
|---|---|---|---|---|
| `catalogo` | Go 1.27 | 50051 | `go test ./...` | `go test -tags=integration -run Integracion ./...` |
| `notificaciones` | Java 21, Spring Boot | 50052 | `mvn test -DexcludedGroups=integracion` | `mvn test -Dgroups=integracion` |

Ambos implementan `grpc.health.v1.Health`, que usan los probes y el smoke test.

## 3. Diagrama del pipeline

Fuente: [`diagrams/pipeline.mmd`](diagrams/pipeline.mmd)

```mermaid
flowchart TD
  push["Push o merge"] --> scan["Multibranch: sondeo cada minuto"]
  scan --> cambios["Checkout y detección de cambios"]
  cambios -->|"nada de la práctica cambió"| fin["Fin: no se construye ni despliega"]
  cambios --> comp["Compilación"]
  subgraph ci["Pod agente de CI (go, maven, kaniko, trivy, crane, helm)"]
    cambios
    comp --> unit["Pruebas unitarias + JUnit"]
    unit --> integ["Prueba de integración + JUnit"]
    integ --> chart["helm lint y helm template"]
    chart --> kaniko["Kaniko: imagen en .tar"]
    kaniko --> trivy["Trivy: CRITICAL = 0"]
    trivy --> publicar["crane: publica tag = hash corto"]
  end
  unit -->|"falla"| alto["Pipeline detenido: sin imagen ni despliegue"]
  integ -->|"falla"| alto
  trivy -->|"vulnerabilidad crítica"| alto2["Pipeline detenido: no se publica"]
  trivy -->|"otras ramas"| finci["Fin: solo CI"]
  publicar -->|"develop"| stg["Pod de CD: helm upgrade en staging"]
  publicar -->|"main"| input{"Aprobación manual"}
  input -->|"aprobada"| prod["Pod de CD: helm upgrade en produccion"]
  input -->|"rechazada o 4 h sin respuesta"| fin2["Build abortado: produccion intacta"]
  stg --> smoke["Smoke test: grpcurl Health/Check"]
  prod --> smoke
  stg -.->|"pods sin Ready"| atomic["--atomic vuelve a la revisión anterior"]
  prod -.->|"pods sin Ready"| atomic
  smoke -->|"SERVING"| ok["Despliegue correcto"]
  smoke -->|"falla"| rb["helm rollback a la revisión previa"]
```

| Rama | CI, imagen y escaneo | Publica imagen | Despliega en |
|---|---|---|---|
| `develop` | Sí | Sí | `staging`, automático |
| `main` | Sí | Sí | `produccion`, con aprobación |
| Otras | Sí | No | Ninguno |

**Detección de cambios.** El pipeline compara la carpeta de cada servicio con el último build exitoso de la rama. En el primer build no hay referencia y se construyen ambos. Si solo cambia el chart, se despliega sin construir imágenes.

## 4. Diagrama de despliegue

Fuente: [`diagrams/despliegue.mmd`](diagrams/despliegue.mmd)

```mermaid
flowchart LR
  gh["GitHub: ramas develop y main"]
  ghcr["GHCR: ticketera-catalogo y ticketera-notificaciones"]
  subgraph k8s["Clúster kind"]
    subgraph nsj["namespace jenkins"]
      ctrl["Jenkins (SA jenkins-controller)"]
      cred[("Jenkins Credentials: ghcr, k8s-deployer-token")]
      ci["Pod agente de CI"]
      cd["Pod agente de CD: helm y grpcurl"]
      sa["SA jenkins-deployer"]
    end
    subgraph nss["namespace staging"]
      rs["Role jenkins-helm-deployer"]
      s1["catalogo x1 :50051"]
      s2["notificaciones x1 :50052"]
    end
    subgraph nsp["namespace produccion"]
      rp["Role jenkins-helm-deployer"]
      p1["catalogo x2 :50051"]
      p2["notificaciones x2 :50052"]
    end
  end
  ctrl -->|"sondeo 1 min"| gh
  ctrl --> ci
  ctrl --> cd
  cred --> ci
  cred --> cd
  ci -->|"publica imagen escaneada"| ghcr
  cd -->|"token de"| sa
  sa -. "RoleBinding" .-> rs
  sa -. "RoleBinding" .-> rp
  cd -->|"helm upgrade"| nss
  cd -->|"helm upgrade"| nsp
  ghcr -->|"pull"| nss
  ghcr -->|"pull"| nsp
```

## 5. Decisiones técnicas

| Decisión | Alternativa | Motivo |
|---|---|---|
| Tag con el hash corto del commit | `latest` | El hash identifica qué código corre y permite volver a él. `latest` cambia de contenido sin cambiar de nombre: el Deployment no detecta el cambio y un rollback apuntaría a la misma etiqueta. |
| `helm upgrade --install --atomic --wait` | `helm upgrade` simple | `--wait` espera a que los pods estén Ready y `--atomic` revierte si no lo logran. |
| `helm rollback` tras un smoke test fallido | Confiar solo en `--atomic` | `--atomic` termina cuando Helm da por bueno el despliegue. Lo que falle después no lo revierte, así que el pipeline lo hace de forma explícita. |
| Kaniko genera un `.tar`, Trivy lo revisa y crane lo publica | Publicar con Kaniko y escanear después | Una imagen con vulnerabilidades críticas nunca llega al registro, y se publica exactamente el archivo escaneado. |
| Comparar con el último build exitoso | Comparar con el commit anterior | Si un build falla, su cambio no se pierde: entra en el siguiente. |
| `--reset-then-reuse-values` | `--reuse-values` | Conserva el tag del servicio que no cambió y también toma los valores nuevos del chart. |
| Dos pods, uno de CI y otro de CD | Un solo pod | La espera de aprobación no ocupa memoria, y el código de las pruebas no convive con el token del clúster. |
| `HELM_DRIVER=configmap` | Secrets, por defecto en Helm | La cuenta de despliegue no necesita permiso para leer Secrets. |

**Alcance de `--atomic`:** cubre pods que no llegan a Ready, imágenes que no se pueden descargar y errores al aplicar los recursos. No cubre fallos posteriores al despliegue, cambios en datos externos ni la eliminación del pod que ejecuta Helm: en ese último caso el release queda pendiente y se corrige con `helm rollback`.

**Producción sin interrupción:** con `maxUnavailable: 0`, un pod anterior solo se retira cuando el nuevo ya está Ready.

## 6. Seguridad

- El token del registro y el del clúster están solo en Jenkins Credentials. El Jenkinsfile contiene únicamente sus ID.
- El token del clúster pertenece a `jenkins-deployer`, cuyos permisos existen solo en `staging` y `produccion`.
- Los pods agentes no montan el token de su ServiceAccount.
- Kaniko construye sin Docker daemon y sin acceso a credenciales.

## 7. Evidencia de las demostraciones

> Pendiente: guardar las capturas en `docs/evidencias/` con estos nombres y reemplazar cada línea por la imagen. Los pasos están en la [guía](GUIA_OPERACION.md#4-las-4-demostraciones).

1. **Cambio en develop llega a staging:** `demo1-pipeline.png`, `demo1-staging.png`
2. **Merge a main llega a producción tras la aprobación:** `demo2-aprobacion.png`, `demo2-produccion.png`
3. **Prueba rota detiene el pipeline:** `demo3-pipeline.png`, `demo3-junit.png`
4. **Readiness fallido se revierte solo:** `demo4-historial-helm.png`, `demo4-produccion-responde.png`

## 8. Conclusiones

- Un pipeline como código hace que cada cambio pase por los mismos controles, y que el propio proceso se revise en un Pull Request.
- Usar el hash del commit como tag permite saber qué versión corre en cada ambiente y volver a una anterior.
- El rollback automático necesita dos piezas: `--atomic` para los pods que no arrancan bien y un smoke test con reversión explícita para lo que falla después.
- Separar credenciales, permisos y ambientes limita el alcance de un error: Jenkins no puede modificar nada fuera de `staging` y `produccion`.
