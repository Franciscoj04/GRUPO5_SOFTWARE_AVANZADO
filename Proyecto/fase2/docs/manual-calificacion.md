# Manual de calificación — levantar y probar todo (Fase 2, Plataforma)

Todo corre en **una PC con Docker**, sin nube (el enunciado permite máquinas locales). Clúster `kind`: 1 control-plane + 2 workers.
Los comandos se ejecutan desde **Git Bash** (Windows) o cualquier shell POSIX, parados en `Proyecto/fase2`.

## 1. Requisitos en la PC de calificación
| Herramienta | Comprobar | Nota |
|---|---|---|
| Docker Desktop / Engine | `docker info` | **≥ 10 GB de RAM** para Docker (WSL2: `.wslconfig` → `memory=12GB`); ≥ 6 CPU |
| kind | `kind version` | |
| kubectl | `kubectl version --client` | |
| helm 3 | `helm version` | |
| k6 | `k6 version` | |
| openssl, curl, python | | `python3`/`python`/`py` (cualquiera) |
| Internet | | descarga imágenes (Kafka, Strimzi, Jenkins, Prometheus…); **hacerlo el día anterior** |

Antes de empezar: cerrar programas pesados; la venta flash corre k6 y el clúster en la misma máquina.

## 2. Levantar todo (un solo comando, ~25–40 min la primera vez)
```bash
cd Proyecto/fase2
GRAFANA_PASSWORD='<elige-una>' ./scripts/k8s/00-levantar-todo.sh
```
Hace, en orden: clúster kind → namespaces + metrics-server → Secrets aleatorios → Strimzi/Kafka KRaft (3 brokers, RF=3) → PostgreSQL×3, Redis, Keycloak →
Schema Registry, Envoy, Jenkins → registro de esquemas Avro → Prometheus + Grafana (+ dashboards) → build y `kind load` de las 3 imágenes →
`helm upgrade --install` de inventory, payments, monolito → evento de 1,000 asientos → credencial `kubeconfig-sa` en Jenkins → verificación.
Es idempotente: si algo falla a medias se puede volver a ejecutar. Para saltar el build: `SKIP_BUILD=1`.

Accesos: fachada gRPC `localhost:30080` · Grafana `http://localhost:32001` (admin / tu contraseña) · Jenkins `http://localhost:32000`
(usuario `admin`, clave: `kubectl -n plataforma get secret jenkins-admin -o jsonpath='{.data.password}' | base64 -d`).

**Día anterior:** correr el comando completo una vez, luego `./scripts/calificacion/ensayo.sh` y `./scripts/calificacion/venta-flash.sh`.
Si el clúster ya existe y solo se reinició Docker: `kubectl get pods -A` (los StatefulSets vuelven solos). Para empezar de cero: `kind delete cluster --name ticketera-fase2`.

## 3. Verificación rápida (evidencia de "sistema arriba")
```bash
./scripts/k8s/99-verificar.sh           # get ns,nodes,svc -A + helm list -A + pods + PVC + HPA + PDB
./scripts/calificacion/diagnostico.sh   # resumen de salud y eventos Warning
```
Esperado: 3 nodos Ready; `inventory`, `payments`, `monolito` ≥ 2/2 réplicas en nodos distintos (`kubectl -n aplicacion get pods -o wide`);
3 brokers `ticketera-dual-*`; 6 `KafkaTopic` Ready; PVC Bound; HPA con `cpu: x%/60%` (no `<unknown>`).

## 4. Venta flash (500 VUs × 2 min, evento de 1,000 asientos)
```bash
./scripts/calificacion/venta-flash.sh                  # carga completa
DRENAR_EN=40 ./scripts/calificacion/venta-flash.sh     # + drena un worker a los 40 s (prueba de nodo en pleno ataque)
VUS=50 DURATION=30s ./scripts/calificacion/venta-flash.sh   # ensayo corto
```
Cada corrida crea un **evento nuevo** (UUID nuevo, 1,000 asientos LIBRES), así que se puede repetir sin limpiar. Guarda en `docs/evidencias/venta-flash-<fecha>/`:
salida de k6, resumen JSON, línea de tiempo del HPA, estado antes/después y `verificacion-cero-sobreventa.txt`.
Verificación suelta: `./scripts/calificacion/verificar-cero-sobreventa.sh [evento-id]`.
Capturas de Grafana: abrir los dos dashboards "Ticketera Fase 2" con rango "últimos 15 min" justo después.

**Resultados medidos en la PC de desarrollo (kind, k6 en la misma máquina), 2026-12-18:**
| Corrida | p95 ReservarAsiento | errores técnicos | cero sobreventa | HPA |
|---|---|---|---|---|
| 500 VU × 2 min, sin drenar | 1.09 s | 0.14 % (cumple <1 %) | OK: 1000 comprometidos, 0 con 2 dueños | hasta 8 réplicas |
| 500 VU × 2 min, drenando un worker a los 40 s | 794 ms | 9.7 % (no cumple) | OK: 1000 comprometidos, 0 con 2 dueños | hasta 8 réplicas |
El objetivo de p95 de ADR-08 (≤ 300 ms) **no se cumplió** en este hardware: k6 y los 3 nodos comparten CPU y no hay tiempo de espera entre peticiones,
por lo que tras agotarse los asientos la carga son conflictos de negocio a ~1,200 req/s. Se reporta tal cual; el objetivo no se cambia a posteriori.

## 5. Fallas del auxiliar (troubleshooting en vivo)
`./scripts/calificacion/falla.sh listar` · `./falla.sh <caso> inyectar|restaurar` · `./diagnostico.sh [servicio]` · `./ensayo.sh [casos]` (inyecta→síntoma→restaura, para practicar).

| Qué hará el auxiliar | Caso | Cómo se diagnostica | Cómo se corrige |
|---|---|---|---|
| Eliminar pods de Pagos en plena venta | `borrar-pods-pagos` | `kubectl -n aplicacion get pods -l app.kubernetes.io/name=payments`; Grafana: lag `pagos-operacion` sube | El ReplicaSet los recrea solo; el lag se drena. Verificar `verificar-cero-sobreventa.sh`: sin pagos duplicados (idempotencia Redis + outbox) |
| Drenar un nodo | `drenar-nodo` | `kubectl get nodes`, `kubectl get pods -A -o wide` | Los PDB mantienen ≥1 réplica; al terminar `kubectl uncordon <nodo>`. **No drenar el nodo `rol=datos`** (BD de instancia única con volumen local) |
| Romper un Secret | `romper-secret` | pod nuevo `Error/CrashLoopBackOff`; `kubectl logs <pod>`: *password authentication failed* | Restaurar el valor del Secret y `kubectl rollout restart deploy/payments` |
| Romper un probe | `romper-probe` | `kubectl describe pod`: *Readiness probe failed … :59999*; rollout detenido, réplicas viejas siguen sirviendo | `kubectl rollout undo deploy/inventory` o `helm rollback inventory 0 -n aplicacion` |
| Detener un broker de Kafka | `detener-broker` | `kubectl -n datos get pods`; Grafana: particiones sub-replicadas; RF=3/minISR=2 → sigue escribiendo | Strimzi recrea el broker (~30 s); `kubectl -n datos wait kafka/ticketera --for=condition=Ready` |
| Desplegar versión defectuosa con Helm | `helm-defectuoso` | `ErrImagePull/ImagePullBackOff`; `helm history payments -n aplicacion` (revisión *failed*) | `helm rollback payments 0 -n aplicacion --wait` |
| Agregar latencia a un servicio | `latencia` | Grafana técnico: p95/p99 suben; `kubectl logs`: deadline exceeded / CB abierto | Eliminar el pod afectado (se recrea limpio) o `./falla.sh latencia restaurar` |

Comandos de cabecera para cualquier falla: `kubectl get pods -A -o wide` · `kubectl describe pod <p>` · `kubectl logs <p> [--previous]` ·
`kubectl get events -A --sort-by=.lastTimestamp | tail` · `helm list -A` / `helm history <rel>` · `kubectl top pods -A`.

## 6. Prueba de rollback con Helm (evidencia pedida a Operación)
```bash
./scripts/calificacion/falla.sh helm-defectuoso inyectar   # upgrade con tag roto -> falla, pods viejos siguen vivos
./scripts/calificacion/falla.sh helm-defectuoso restaurar  # helm rollback payments 0
helm history payments -n aplicacion
```

## 7. Jenkins (opcional el día de la calificación)
- `kubeconfig-sa` se crea sola (`scripts/k8s/11-jenkins-credenciales.sh`).
- `registry-creds` requiere usuario/token del registry (Docker Hub `franciscoj04` u otro): crearla en *Manage Jenkins → Credentials* (tipo *Username with password*, id `registry-creds`).
- Crear un job *Pipeline from SCM* apuntando al repo y a `Proyecto/fase2/Jenkinsfile`. Los agentes son pods en `plataforma` (SA `jenkins-agent`).
- Para el pipeline las imágenes se publican con tag = SHA; el despliegue manual usa `TAG=local` (imágenes cargadas con `kind load`).

## 8. Limitaciones conocidas (decirlas antes de que pregunten)
- **BD de instancia única.** PostgreSQL×3, Redis y Keycloak son 1 réplica con volumen local fijado al nodo `rol=datos`; drenar ese nodo detiene las ventas. Producción real: PostgreSQL replicado (p. ej. CloudNativePG/Patroni) y almacenamiento de red.
- **Alta disponibilidad del plano de control:** no implementada (1 control-plane); es punto extra del enunciado.
- **Monolito sin `/metrics`:** sin panel propio; las métricas RED salen de Envoy, inventory y payments.
- **Hardware compartido:** nodos kind = contenedores de la misma PC; el drenaje no simula la caída física de una máquina.
- **Latencia objetivo (ADR-08) no cumplida** en este entorno (ver tabla de la sección 4).
- Los scripts `00-levantar-todo.sh` se validaron por partes (cada paso individual y los scripts de calificación sobre el clúster real), no de principio a fin en una máquina limpia: **ensayarlo el día anterior**.
