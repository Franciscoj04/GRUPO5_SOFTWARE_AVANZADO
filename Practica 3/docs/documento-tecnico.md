# Práctica 3 — Flujo de eventos de una orden con Kafka, Avro y Redis

Grupo 5 · Software Avanzado · Vacaciones de Diciembre 2026

## Índice

1. [Introducción](#1-introducción)
2. [Arquitectura y despliegue](#2-arquitectura-y-despliegue)
3. [Diagrama del flujo de eventos](#3-diagrama-del-flujo-de-eventos)
4. [Diagrama de secuencia del consumidor idempotente](#4-diagrama-de-secuencia-del-consumidor-idempotente)
5. [Evolución de esquema](#5-evolución-de-esquema)
6. [Prueba de duplicados](#6-prueba-de-duplicados)
7. [Matriz de decisiones técnicas](#7-matriz-de-decisiones-técnicas)
8. [Troubleshooting y operación](#8-troubleshooting-y-operación)
9. [Reproducción paso a paso](#9-reproducción-paso-a-paso)
10. [Organización del trabajo en Git](#10-organización-del-trabajo-en-git)

## 1. Introducción

Cuando un comprador confirma su compra, Pagos, Inventario y Notificaciones deben enterarse. Si
cada servicio llamara directamente a los demás, la caída de uno detendría la venta. Con eventos,
cada servicio reacciona por su cuenta. Kafka entrega **al menos una vez**, así que un evento puede
llegar repetido y un cobro repetido es un problema real.

Esta práctica construye el flujo de una orden sobre Apache Kafka (operador Strimzi, modo KRaft)
con eventos Avro registrados en Apicurio Registry. El consumidor de Pagos procesa cada orden **una
sola vez** con claves de idempotencia en Redis, y se demuestra una evolución de esquema compatible.

| Bloque | Responsable | Contenido |
|---|---|---|
| Infraestructura y contratos | Integrante 1 | `k8s/01`–`05`, `install.sh`, `schemas/` |
| Productor gRPC y evolución de esquemas | Integrante 2 | `productor/` (Go), `scripts/test-esquemas.sh` |
| Consumidor idempotente y pruebas | Integrante 3 | `consumidor/` (Java), `scripts/test-duplicados.sh` |

## 2. Arquitectura y despliegue

Todo corre en un clúster `kind` (`ticketera-cluster`), namespace `ticketera`, y se levanta con
`install.sh` (solo `kubectl apply`).

| Componente | Manifiesto | Detalle |
|---|---|---|
| Strimzi Cluster Operator | `install.sh` | instalado en el namespace |
| Kafka `ticketera-kafka` + `KafkaNodePool dual-role` | `01`, `02` | KRaft, controller + broker |
| `KafkaTopic` | `03` | `ordenes.creadas` (3 part.), `pagos.procesados`, `ordenes.dlq` |
| Apicurio Registry 3.x | `04` | compatibilidad global `BACKWARD`, API `/apis/ccompat/v7` |
| Redis 7.4 | `05` | AOF (`appendonly yes`) sobre un PVC: las claves sobreviven a reinicios |
| Productor (Go) y Consumidor (Java) | `06` | imágenes locales cargadas con `kind load` |

Contratos Avro en `schemas/`: `OrdenCreada.avsc` (v1), `OrdenCreada_v2.avsc` (agrega `metodoPago`
opcional) y `PagoProcesado.avsc`. Todos los eventos usan el wire format Confluent/Apicurio (byte
mágico `0` + id de esquema de 4 bytes + Avro binario); no hay JSON sin esquema.

Lenguajes: productor en **Go**, consumidor en **Spring Boot (Java 21)**, distintos como exige el enunciado.

## 3. Diagrama del flujo de eventos

Archivo crudo: [`diagrama-flujo-eventos.mmd`](diagrama-flujo-eventos.mmd).

```mermaid
flowchart LR
    CLI([Cliente gRPC]) -->|CrearOrden| PROD[Productor de Órdenes<br/>Go · idempotente · acks=all]
    PROD -->|registra / consulta esquemas| REG[(Apicurio Registry<br/>BACKWARD)]
    PROD -->|key=ordenId · Avro OrdenCreada| T1

    subgraph KAFKA[Kafka · Strimzi KRaft · namespace ticketera]
        T1[[ordenes.creadas<br/>3 particiones: P0 P1 P2]]
        T2[[pagos.procesados<br/>1 partición]]
        T3[[ordenes.dlq<br/>1 partición]]
    end

    T1 -->|consumer group: pagos<br/>P0, P1, P2| CONS[Consumidor de Pagos<br/>Spring Boot · commit manual]
    CONS -->|SET NX EX 86400<br/>idem:idempotencyKey| REDIS[(Redis<br/>AOF + PVC)]
    CONS -->|lee esquema escritor por id| REG
    CONS -->|PagoProcesado · Avro| T2
    CONS -->|3 fallos: bytes originales + headers| T3
```

Con una sola réplica del consumidor, el grupo `pagos` tiene asignadas las 3 particiones de
`ordenes.creadas`. Si se escala a 2 o 3 réplicas, Kafka las reparte entre los pods.

## 4. Diagrama de secuencia del consumidor idempotente

Diagrama, estados de la clave `idem:*` y detalles de implementación en
[`consumidor-idempotente.md`](consumidor-idempotente.md) (archivo crudo:
[`diagrama-secuencia-consumidor.mmd`](diagrama-secuencia-consumidor.mmd)). Resumen del flujo:

1. `poll()` → decodificar Avro (esquema escritor por id, lector v1).
2. `SET idem:{idempotencyKey} PROCESANDO NX EX 86400`. Si ya existe → ignorar y confirmar offset.
3. Cobro simulado, hasta 3 intentos. Si todos fallan → `ordenes.dlq`, clave `FALLIDO`.
4. Publicar `PagoProcesado` (Avro), marcar `COMPLETADO` e incrementar el contador de cobros.
5. `commitSync(offset+1)` — solo después de todo lo anterior (`enable.auto.commit=false`).

## 5. Evolución de esquema

Detalle en [`evolucion-esquema.md`](evolucion-esquema.md). Evidencia de `scripts/test-esquemas.sh`
ejecutado en el clúster `kind` (`REQUIRE_CONSUMER=1`):

```text
1) Registro de la versión 1
Registrado .../schemas/OrdenCreada.avsc: schema id=4
2) Registro compatible de la versión 2 (metodoPago opcional con default null)
Registrado .../schemas/OrdenCreada_v2.avsc: schema id=5
3) Publicación de un evento v2 a través de CrearOrden
orden publicada: ordenId=orden-esquema-v2-... schema=2 particion=1 offset=101
deployment "consumidor" successfully rolled out
4) Intento de cambio incompatible: monto double -> string
OK: Apicurio rechazó el cambio incompatible con HTTP 409.
```

El consumidor (lector v1) procesó un evento escrito con v2 sin reiniciarse:

```text
[RECIBIDO] orden=orden-v2-1 idem=idem-v2-1 ... schemaId=3 (escrito con esquema v2, leido con lector v1)
[COBRO] orden=orden-v2-1 idem=idem-v2-1 cobrada y PagoProcesado publicado (intento 1)
```

## 6. Prueba de duplicados

`scripts/test-duplicados.sh` publica el mismo evento (mismo `ordenId` e `idempotencyKey`) 100 veces
por gRPC, ejecuta `kubectl rollout restart deployment/consumidor` cuando ya se enviaron decenas de
eventos y verifica tres cosas: estado en Redis, contador de cobros y `PagoProcesado` publicados.

```text
Eventos enviados ........................ 100
Redis idem:idem-orden-dup-1797476355 ..... COMPLETADO (TTL 86373s)
Redis cobros:count:idem-orden-dup-1797476355 ... 1
PagoProcesado nuevos en pagos.procesados  1
PASS: 100 eventos duplicados -> un solo cobro registrado.
```

Evidencia adicional (DLQ, v2) en [`consumidor-idempotente.md`](consumidor-idempotente.md).

## 7. Matriz de decisiones técnicas

| Pregunta | Decisión y razón |
|---|---|
| ¿Por qué la clave del mensaje es el id de la orden? | Kafka elige la partición con el hash de la clave. Con `ordenId`, todos los eventos de una orden caen en la **misma partición** y se leen en el orden en que se publicaron, mientras que órdenes distintas se reparten entre las 3 particiones y se procesan en paralelo. Sin clave se repartirían en round-robin y un evento posterior podría procesarse antes que uno anterior. |
| ¿Qué pasa si el consumidor cae después de cobrar y antes de confirmar el offset? | Kafka no recibió el commit, así que **reentrega** el mensaje al reiniciar. Redis ya tiene `idem:{key}` en `COMPLETADO`, el `SET NX` falla y el consumidor solo confirma el offset: **no hay segundo cobro**. La entrega es *at-least-once* y el efecto es *exactly-once*. Límite conocido: si el pod muere entre publicar `PagoProcesado` y marcar `COMPLETADO` (milisegundos), tras el lease de 30 s se volvería a cobrar; cerrarlo exige transacciones Kafka. |
| ¿Por qué idempotencia en Redis y no solo `enable.idempotence`? | `enable.idempotence` solo evita duplicados por reintentos del *productor* dentro de una sesión. No protege contra reentregas al consumidor ni contra el mismo evento publicado varias veces. El enunciado exige implementarla en el consumidor. |
| ¿Por qué `PROCESANDO` con lease en vez de un `SET NX` plano? | Con `SET NX` plano, si el pod muere después de reservar y antes de cobrar, la redelivery vería la clave y nunca cobraría. Con el lease de 30 s la reserva abandonada se retoma. |
| ¿Por qué commit manual por mensaje? | Un commit automático podría confirmar un mensaje que aún no se cobró. |
| ¿Por qué reintentar 3 veces y mandar a DLQ? | Evita bloquear la partición con un mensaje que siempre falla. Se reenvían los bytes originales (siguen siendo Avro) con headers `x-error`, `x-intentos`, `x-origen-*`. |
| ¿Por qué compatibilidad `BACKWARD`? | Permite agregar campos opcionales con default y que los consumidores con el esquema anterior sigan leyendo. Cambiar `monto` de `double` a `string` rompe a los lectores y Apicurio lo rechaza con HTTP 409. |
| ¿Por qué Redis con AOF y PVC? | Si el pod de Redis se elimina, sin persistencia se pierden las claves y un duplicado volvería a cobrarse. Con AOF + PVC las claves sobreviven (verificado borrando el pod). |

## 8. Troubleshooting y operación

| Situación | Qué se observa | Qué hacer |
|---|---|---|
| Se elimina el pod del broker | el consumidor registra errores y no avanza el offset | Strimzi lo recrea; el consumidor retoma solo desde el último offset confirmado |
| Se borra un `KafkaTopic` | el topic operator lo borra del broker | `kubectl apply -f k8s/03-kafka-topics.yaml` y verificar con `kubectl get kafkatopic -n ticketera` |
| Se borran claves `idem:*` en Redis | un duplicado vuelve a cobrarse | es una limitación real: AOF protege contra la pérdida del pod, no contra un `DEL` explícito. Explicarlo así y, si hace falta, reponer la clave con `SET idem:<key> COMPLETADO EX 86400` para los cobros ya hechos |
| Se reinicia el consumidor a mitad | logs `[IDEMPOTENCIA] duplicado ignorado` | comportamiento esperado |
| Se registra un esquema incompatible | HTTP 409 del registry | revisar `scripts/test-esquemas.sh` y la regla `BACKWARD` |
| Un mensaje falla siempre | `[COBRO] intento 1/3 … 3/3` y `[DLQ]` | revisar `ordenes.dlq` y los headers `x-error`; reproducir con asiento `FAIL-*` |

```bash
kubectl -n ticketera logs deploy/consumidor -f
kubectl -n ticketera exec deploy/redis -- redis-cli KEYS 'idem:*'
kubectl -n ticketera exec deploy/redis -- redis-cli GET cobros:total
kubectl -n ticketera exec ticketera-kafka-dual-role-0 -- /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server localhost:9092 --describe --group pagos
```

## 9. Reproducción paso a paso

Desde la raíz del repositorio:

```bash
kind create cluster --name ticketera-cluster
docker build -f "Practica 3/productor/Dockerfile"  -t ticketera-productor:latest  "Practica 3"
docker build -f "Practica 3/consumidor/Dockerfile" -t ticketera-consumidor:latest "Practica 3"
kind load docker-image ticketera-productor:latest ticketera-consumidor:latest --name ticketera-cluster
cd "Practica 3" && ./install.sh
./scripts/test-esquemas.sh
./scripts/test-duplicados.sh
```

## 10. Organización del trabajo en Git

- `p3-infra-strimzi-redis` → PR #9 (infraestructura y contratos, Integrante 1).
- `feature/practica3-integrante2` → PR #10 (productor y evolución de esquemas, Integrante 2).
- `feat/p3-consumidor` → consumidor, pruebas de duplicados y documentación (Integrante 3).
- Tag de entrega: ver la nota del equipo sobre el nombre `v1.0.0` (ya usado por la práctica 1).
