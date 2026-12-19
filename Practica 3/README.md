# Práctica 3 — Eventos de órdenes con Kafka (Strimzi), Avro y Redis

Flujo de una orden sobre Apache Kafka en Kubernetes (`kind`), con eventos Avro registrados en
Apicurio Registry y un consumidor de Pagos idempotente respaldado por Redis.

Documento técnico completo: [`docs/documento-tecnico.md`](docs/documento-tecnico.md).

## Estructura

```text
Practica 3/
├── install.sh                 # kubectl apply: Strimzi, Kafka, tópicos, Apicurio, Redis, productor, consumidor
├── k8s/                       # manifiestos 01..06
├── schemas/                   # OrdenCreada.avsc (v1), OrdenCreada_v2.avsc, PagoProcesado.avsc
├── productor/                 # Go · gRPC CrearOrden · Avro · productor idempotente
├── consumidor/                # Spring Boot (Java 21) · grupo pagos · Redis · DLQ
├── scripts/
│   ├── test-esquemas.sh       # evolución compatible v1→v2 y rechazo incompatible (HTTP 409)
│   └── test-duplicados.sh     # 100 duplicados + reinicio del consumidor → un solo cobro
└── docs/
```

## Levantar el entorno

Desde la raíz del repositorio (requiere Docker, `kind` y `kubectl`):

```bash
kind create cluster --name ticketera-cluster

docker build -f "Practica 3/productor/Dockerfile"  -t ticketera-productor:latest  "Practica 3"
docker build -f "Practica 3/consumidor/Dockerfile" -t ticketera-consumidor:latest "Practica 3"
kind load docker-image ticketera-productor:latest ticketera-consumidor:latest --name ticketera-cluster

cd "Practica 3" && ./install.sh
```

Endpoints dentro del namespace `ticketera`:

| Servicio | Dirección |
|---|---|
| Kafka | `ticketera-kafka-kafka-bootstrap:9092` |
| Apicurio Registry | `http://apicurio-registry:8080/apis/ccompat/v7` |
| Redis | `redis:6379` (AOF + PVC) |
| Productor gRPC | `productor:8080` (`CrearOrden`) |

## Pruebas

```bash
./scripts/test-esquemas.sh      # REQUIRE_CONSUMER=1 para exigir el consumidor desplegado
./scripts/test-duplicados.sh    # termina con PASS/FAIL
```

`test-esquemas.sh` necesita `python3` y `curl`. En Windows conviene ejecutarlos desde WSL o Git
Bash; los `.sh` se versionan con LF (ver `.gitattributes` en la raíz).

## Componentes

- **Productor** (`productor/`): valida la solicitud gRPC, registra `OrdenCreada` en el registry y
  publica en `ordenes.creadas` con clave `ordenId`, `enable.idempotence=true` y `acks=all`.
- **Consumidor** (`consumidor/`): grupo `pagos`, `enable.auto.commit=false`. Reserva
  `idem:{idempotencyKey}` con `SET NX EX 86400`, simula el cobro (3 intentos), publica
  `PagoProcesado` en `pagos.procesados` o envía el mensaje a `ordenes.dlq`, y solo entonces
  confirma el offset.
- Detalles: [`docs/consumidor-idempotente.md`](docs/consumidor-idempotente.md) y
  [`docs/evolucion-esquema.md`](docs/evolucion-esquema.md).
