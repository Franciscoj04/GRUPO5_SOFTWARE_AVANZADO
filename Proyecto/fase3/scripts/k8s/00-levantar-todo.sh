#!/usr/bin/env bash
# Levanta TODO el entorno de Fase 2 desde cero en una PC con Docker (kind). Idempotente: se puede re-ejecutar.
# Requisitos: docker (>=10 GB para Docker Desktop/WSL2), kind, kubectl, helm, k6, git-bash. Ver docs/manual-calificacion.md
# Uso:   GRAFANA_PASSWORD=algo ./00-levantar-todo.sh        (opcional: TAG=local CLUSTER=ticketera-fase2 SKIP_BUILD=1)
set -euo pipefail
export PATH="$HOME/bin:$PATH"
FASE2="$(cd "$(dirname "$0")/../.." && pwd)"
CLUSTER="${CLUSTER:-ticketera-fase2}"; TAG="${TAG:-local}"; REGISTRY="${REGISTRY:-docker.io/franciscoj04}"
if [ -z "${GRAFANA_PASSWORD:-}" ]; then GRAFANA_PASSWORD="$(openssl rand -hex 6)"; echo ">> GRAFANA_PASSWORD generada: $GRAFANA_PASSWORD  (guárdala)"; fi
export GRAFANA_PASSWORD
step() { echo; echo "================ $* ================"; }

step "0. Verificando herramientas"
for t in docker kind kubectl helm k6 openssl; do command -v "$t" >/dev/null || { echo "FALTA: $t"; exit 1; }; done
docker info >/dev/null 2>&1 || { echo "Docker no está corriendo"; exit 1; }
MEM=$(docker info --format '{{.MemTotal}}'); [ "$MEM" -ge 9000000000 ] || echo "AVISO: Docker tiene $((MEM/1024/1024/1024)) GiB; se recomiendan >=10 GiB (Kafka x3 + Jenkins + Prometheus)"

step "1. Clúster kind (1 control-plane + 2 workers)"
if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then echo "ya existe $CLUSTER"; else
  kind create cluster --config "$FASE2/k8s/kind-config.yaml"; fi
kubectl config use-context "kind-$CLUSTER" >/dev/null
kubectl wait --for=condition=Ready nodes --all --timeout=180s

cd "$FASE2/scripts/k8s"
step "2. Base: namespaces + metrics-server";  ./01-base.sh
step "2a. Borde (Traefik y cert-manager)";     ./02b-edge-controllers.sh
step "2b. Origen público de Keycloak";          ./03-edge-config.sh
step "3. Secrets (aleatorios, no van a git)";  ./04-secrets.sh
step "4. Kafka (Strimzi KRaft)";               ./02-strimzi.sh
step "5. Datos: PostgreSQL x3, Redis, Keycloak"; ./05-datos.sh
step "6. Plataforma: Schema Registry, Envoy, Jenkins"; ./06-plataforma.sh
step "6b. Registry interno de imágenes"; ./13-registry.sh
step "7. Esquemas Avro";                        ./07-registrar-esquemas.sh
step "8. Prometheus + Grafana";                 ./08-observabilidad.sh

if [ -z "${SKIP_BUILD:-}" ]; then
  step "9. Construyendo imágenes y cargándolas en kind"
  for pair in "inventory:services/inventory" "payments:services/payments" "monolito:monolito"; do
    n=${pair%%:*}; d=${pair##*:}
    docker build -q -t "$REGISTRY/ticketera-$n:$TAG" "$FASE2/$d" &
  done; wait
  for n in inventory payments monolito; do kind load docker-image "$REGISTRY/ticketera-$n:$TAG" --name "$CLUSTER"; done
fi
step "10. Aplicaciones (helm upgrade --install)"; REGISTRY="$REGISTRY" TAG="$TAG" ./09-apps.sh
step "11. Migración de datos Fase 1 -> BD propias (Inventario y Pagos)"; ./12-migrar-datos.sh
step "11b. Evento de la venta flash (1,000 asientos)"; "$FASE2/scripts/calificacion/reset-evento.sh"
step "12. Credenciales y job en Jenkins"; { ./11-jenkins-credenciales.sh && ./14-jenkins-job.sh; } || echo "(Jenkins aún no listo; reintentar 11-jenkins-credenciales.sh y 14-jenkins-job.sh)"
step "13. Verificación"; ./99-verificar.sh | tail -n 60

cat <<MSG

LISTO.   Fachada gRPC: localhost:30080 | Grafana: http://localhost:32001 (admin / $GRAFANA_PASSWORD) | Jenkins: http://localhost:32000
Siguiente: scripts/calificacion/venta-flash.sh   y   scripts/calificacion/falla.sh listar
MSG
