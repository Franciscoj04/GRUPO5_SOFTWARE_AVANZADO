# Manual de calificación — levantar y probar todo (Fase 2)

Todo corre en **una PC con Docker, sin nube** (el enunciado permite máquinas locales): clúster `kind` con 1 control-plane + 2 workers.
Los comandos se ejecutan en **Git Bash** (Windows) o cualquier shell POSIX, parados en `Proyecto/fase2`.

## 0. Lo único que le toca hacer a quien califica
| # | Qué | Cuándo | Cómo |
|---|---|---|---|
| 1 | Preparar la PC (Docker ≥ 10 GB, kind, kubectl, helm, k6) | día anterior | sección 1 |
| 2 | **Levantar todo** con un comando | día anterior (~30–40 min, descarga imágenes) | sección 2 |
| 3 | **Ensayar** venta flash y fallas | día anterior | secciones 4 y 5 |
| 4 | Subir la rama a GitHub y correr el pipeline de Jenkins | antes de la defensa | sección 7 |
| 5 | Tomar capturas de Grafana (opcional, ya hay de la corrida de desarrollo) | tras la venta flash | sección 4 |
| 6 | Durante la calificación: `falla.sh`, `diagnostico.sh`, `venta-flash.sh` | en vivo | secciones 4 y 5 |

Todo lo demás (código, charts, manifiestos, dashboards, scripts, ADR, reporte, runbook, evidencias de desarrollo) ya está hecho y probado en el clúster de desarrollo.

## 1. Requisitos en la PC de calificación
| Herramienta | Comprobar | Nota |
|---|---|---|
| Docker Desktop / Engine | `docker info` | **≥ 10 GB de RAM** para Docker (WSL2: `.wslconfig` → `memory=12GB`) y ≥ 6 CPU |
| kind · kubectl · helm 3 · k6 | `kind version` … | |
| openssl, curl, python (`python3`/`python`/`py`) | | |
| Internet | | descarga imágenes: **hacerlo el día anterior** |
Cerrar programas pesados antes de la venta flash: k6 y el clúster comparten la máquina.

## 2. Levantar todo (un comando)
```bash
cd Proyecto/fase2
GRAFANA_PASSWORD='<elige-una>' ./scripts/k8s/00-levantar-todo.sh
```
Orden: clúster kind → namespaces + metrics-server → Secrets aleatorios → Strimzi/Kafka KRaft (3 brokers, RF=3) → PostgreSQL×3, Redis, Keycloak →
Schema Registry, Envoy, Jenkins → registry interno → esquemas Avro → Prometheus + Grafana (+ dashboards) → build y `kind load` de las 3 imágenes →
`helm upgrade --install` (inventory, payments, monolito) → **migración de datos Fase 1 → BD propias** (Job) → evento de 1,000 asientos → credenciales y job en Jenkins → verificación.
Es idempotente (se puede re-ejecutar). `SKIP_BUILD=1` salta el build. Empezar de cero: `kind delete cluster --name ticketera-fase2`.

Accesos: fachada gRPC `localhost:30080` · Grafana `http://localhost:32001` (`admin` / tu contraseña) · Jenkins `http://localhost:32000`
(`admin`; clave: `kubectl -n plataforma get secret jenkins-admin -o jsonpath='{.data.password}' | base64 -d`).

**Verificación rápida** (evidencia de "sistema arriba"):
```bash
./scripts/k8s/99-verificar.sh            # get ns,nodes,svc -A + helm list -A + pods + PVC + HPA + PDB
./scripts/calificacion/diagnostico.sh    # resumen de salud
```
Esperado: 3 nodos Ready; inventory/payments/monolito ≥ 2/2 en nodos distintos; 3 brokers `ticketera-dual-*`; 6 `KafkaTopic` Ready; PVC Bound; HPA con `cpu: x%/..` (no `<unknown>`).

## 3. Scripts disponibles
| Script | Para qué |
|---|---|
| `scripts/k8s/00-levantar-todo.sh` | todo el entorno (llama a 01…14) |
| `scripts/k8s/12-migrar-datos.sh` | migración Strangler Fig: Inventario (420 asientos + event store, validado) y Pagos |
| `scripts/k8s/13-registry.sh` | registry interno (`registry.plataforma.svc.cluster.local:5000`) + mirror HTTP en los nodos |
| `scripts/k8s/14-jenkins-job.sh` | job `ticketera-fase2` (`BRANCH=<rama>` para elegir rama) |
| `scripts/calificacion/venta-flash.sh` | venta flash 500 VUs × 2 min + evidencia + verificación |
| `scripts/calificacion/falla.sh` | inyecta / restaura las fallas del auxiliar |
| `scripts/calificacion/diagnostico.sh` | primer vistazo ante una falla |
| `scripts/calificacion/ensayo.sh` | practica todas las fallas (inyecta → síntoma → restaura) |
| `scripts/calificacion/verificar-cero-sobreventa.sh` | SQL de integridad (3 BD) |
| `scripts/calificacion/prueba-persistencia.sh` | mata pods con estado y comprueba que los datos siguen |
| `scripts/calificacion/limpiar-saga.sh` | entre ensayos: descarta backlog huérfano de la Saga |
| `scripts/calificacion/reset-evento.sh` | evento nuevo de 1,000 asientos (lo hace solo `venta-flash.sh`) |

## 4. Venta flash (500 VUs × 2 min, evento de 1,000 asientos)
```bash
./scripts/calificacion/venta-flash.sh                  # carga completa
DRENAR_EN=40 ./scripts/calificacion/venta-flash.sh     # + drena un worker a los 40 s (prueba de nodo en pleno ataque)
VUS=50 DURATION=30s ./scripts/calificacion/venta-flash.sh   # ensayo corto
```
Cada corrida crea un **evento nuevo** (UUID nuevo, 1,000 asientos LIBRES): se puede repetir sin limpiar. Guarda en `docs/evidencias/venta-flash-<fecha>/` la salida de k6, el
resumen JSON, la línea de tiempo del HPA, el estado antes/después, el drenaje y `verificacion-cero-sobreventa.txt`. Espera 45 s a que la Saga termine antes de verificar.
**Capturas de Grafana**: abrir los dos dashboards "Ticketera Fase 2" con el rango de la corrida (u "últimos 15 min").

**Resultado de la corrida oficial de desarrollo** (2026-12-18 22:02, con un worker drenado a los 40 s; detalle en `docs/reporte-venta-flash.md`):
| Métrica | Medido | Objetivo (ADR-08) |
|---|---|---|
| p95 `ReservarAsiento` | **145 ms** (p50 69 ms) | ≤ 300 ms ✅ |
| Error técnico | **0.05 %** | < 1 % ✅ |
| Cero sobreventa | **937 VENDIDO + 63 RESERVADO = 1,000**; 0 asientos con 2 dueños, 0 pagos duplicados | ✅ |
| HPA | inventory 2 → **8** réplicas | escala ✅ |
Si en la PC de calificación sale peor: es el hardware compartido con k6. Primer sospechoso: CPU de `postgres-inventory` (`kubectl top pods -A`).

## 5. Fallas del auxiliar (troubleshooting en vivo)
`./scripts/calificacion/falla.sh listar` · `falla.sh <caso> inyectar|restaurar` · `diagnostico.sh [servicio]` · `ensayo.sh [casos]`.
| Qué hará el auxiliar | Caso | Cómo se diagnostica | Cómo se corrige |
|---|---|---|---|
| Eliminar pods de Pagos en plena venta | `borrar-pods-pagos` | `kubectl -n aplicacion get pods -l app.kubernetes.io/name=payments`; Grafana: lag `pagos-operacion` sube | El ReplicaSet los recrea; el lag se drena. `verificar-cero-sobreventa.sh`: sin pagos duplicados |
| Drenar un nodo | `drenar-nodo` | `kubectl get nodes`; `kubectl get pods -A -o wide` | Los PDB mantienen ≥ 1 réplica; `kubectl uncordon <nodo>`. **No drenar el nodo `rol=datos`** (BD de instancia única) |
| Romper un Secret | `romper-secret` | pod nuevo `Error/CrashLoopBackOff`; `kubectl logs <pod>`: *password authentication failed* | restaurar el Secret + `kubectl rollout restart deploy/payments` |
| Romper un probe | `romper-probe` | `kubectl describe pod`: *Readiness probe failed … :59999*; rollout detenido, réplicas viejas siguen | `kubectl rollout undo deploy/inventory` o `helm rollback inventory 0 -n aplicacion` |
| Detener un broker de Kafka | `detener-broker` | `kubectl -n datos get pods`; RF=3/minISR=2 → sigue escribiendo | Strimzi lo recrea (~30 s); `kubectl -n datos wait kafka/ticketera --for=condition=Ready` |
| Versión defectuosa con Helm | `helm-defectuoso` | `ImagePullBackOff`; `helm history payments -n aplicacion` (revisión *failed*) | `helm rollback payments 0 -n aplicacion --wait` |
| Agregar latencia a un servicio | `latencia` | Grafana técnico: p95/p99 suben; logs: *deadline exceeded* / circuito abierto | eliminar el pod afectado (se recrea limpio) o `falla.sh latencia restaurar` |
Cabecera para cualquier falla: `kubectl get pods -A -o wide` · `kubectl describe pod <p>` · `kubectl logs <p> [--previous]` · `kubectl get events -A --sort-by=.lastTimestamp | tail` ·
`helm list -A` / `helm history <rel>` · `kubectl top pods -A`. Más detalle por falla: `docs/runbook.md`.

## 6. Persistencia y rollback (evidencia pedida a Plataforma/Operación)
```bash
./scripts/calificacion/prueba-persistencia.sh               # PostgreSQL x3, Redis y Kafka: mata el pod y comprueba que los datos siguen
./scripts/calificacion/falla.sh helm-defectuoso inyectar    # upgrade con tag roto: falla, pods viejos siguen vivos
./scripts/calificacion/falla.sh helm-defectuoso restaurar   # helm rollback payments 0
helm history payments -n aplicacion
```

## 7. Jenkins (pipeline como código, agentes como pods)
`00-levantar-todo.sh` ya dejó: credencial `kubeconfig-sa`, credencial `registry-creds` (ficticia, para el registry interno), RBAC acotado, el registry interno y el job `ticketera-fase2`.
**Lo único manual:** el job clona de GitHub, así que **la rama debe estar subida**.
```bash
git push origin <tu-rama>
BRANCH=<tu-rama> ./scripts/k8s/14-jenkins-job.sh                 # apunta el job a esa rama
```
En Jenkins → `ticketera-fase2` → *Build with Parameters*: `REGISTRY=registry.plataforma.svc.cluster.local:5000`, `REGISTRY_INSECURE=true`, `PUSH_AND_DEPLOY=true`.
El pipeline compila, prueba (Go + Java), construye con Kaniko, publica con tag = SHA corto y despliega con `helm upgrade --install --atomic`. Rollback manual: parámetros
`ROLLBACK_RELEASE=payments` y `ROLLBACK_REVISION=0`, o `helm rollback payments 0 -n aplicacion`.
Con Docker Hub: crear en Jenkins la credencial `registry-creds` (usuario + token reales) y usar `REGISTRY=docker.io/<usuario>` con `REGISTRY_INSECURE=false`.
> **No se pudo probar de punta a punta en desarrollo** (el pipeline necesita la rama en GitHub). Sí se validaron: el registry interno (push por HTTP desde un pod y pull desde los nodos),
> los permisos de la ServiceAccount (`kubectl auth can-i`, incluido `get namespaces` que usa `--create-namespace`) y la creación del job. Ensayarlo el día anterior.

## 8. Limitaciones conocidas (decirlas antes de que pregunten)
- **BD de instancia única.** PostgreSQL×3, Redis y Keycloak son 1 réplica con volumen local fijado al nodo `rol=datos`; drenar *ese* nodo detiene las ventas. Producción: PostgreSQL replicado (CloudNativePG/Patroni) y almacenamiento de red.
- **Alta disponibilidad del plano de control:** no implementada (1 control-plane); es punto extra.
- **`synchronous_commit=off` en `postgres-inventory`:** ante la caída súbita del nodo puede perderse <1 s de commits; decisión de laboratorio para la venta flash (ADR-10 y reporte).
- **Hardware compartido:** nodos kind = contenedores de la misma PC; el drenaje no simula la caída física de una máquina.
- **Saga:** el consumidor `BoletoEmitido` bloquea su partición hasta ~2.5 min con un evento "fuera de orden"; un backlog viejo se ve como lag fijo → `limpiar-saga.sh`.
- Los scripts se validaron **por partes** sobre el clúster real; `00-levantar-todo.sh` no se corrió de principio a fin en una máquina limpia → **ensayarlo el día anterior**.
