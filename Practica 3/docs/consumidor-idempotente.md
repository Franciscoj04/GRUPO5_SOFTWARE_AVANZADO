# Consumidor idempotente de Pagos (Integrante 3)

Microservicio Spring Boot (Java 21) en `consumidor/`. Consumer group `pagos` sobre
`ordenes.creadas`; publica `PagoProcesado` en `pagos.procesados` y los fallos en `ordenes.dlq`.
La garantía de "un solo cobro" la da **Redis** (no la configuración de Kafka).

## Diagrama de secuencia

Archivo crudo: [`diagrama-secuencia-consumidor.mmd`](diagrama-secuencia-consumidor.mmd).

```mermaid
sequenceDiagram
    autonumber
    participant K as Kafka (ordenes.creadas)
    participant C as Consumidor (grupo pagos)
    participant R as Redis
    participant P as pagos.procesados
    participant D as ordenes.dlq

    K->>C: poll() -> OrdenCreada (Avro, key=ordenId)
    C->>C: decodificar (schema id -> registry, lector v1)
    C->>R: SET idem:{key} PROCESANDO NX EX 86400
    alt clave ya existe (COMPLETADO / FALLIDO)
        R-->>C: nil
        C->>K: commitSync(offset+1)  (sin cobrar)
    else reservada
        R-->>C: OK
        loop hasta 3 intentos
            C->>C: cobro simulado
        end
        alt cobro exitoso
            C->>P: PagoProcesado (Avro, acks=all)
            C->>R: SET idem:{key} COMPLETADO + INCR cobros:count:{key}
            C->>K: commitSync(offset+1)
        else 3 fallos
            C->>D: bytes originales + headers x-error, x-intentos
            C->>R: SET idem:{key} FALLIDO
            C->>K: commitSync(offset+1)
        end
    end
```

## Estados de la clave `idem:{idempotencyKey}` (TTL 24 h)

| Valor | Significado | Redelivery |
|---|---|---|
| `PROCESANDO:<ms>` | un consumidor reservó y está cobrando | espera; si pasan más de 30 s (lease) se retoma |
| `COMPLETADO` | cobro hecho y `PagoProcesado` publicado | se ignora y se confirma el offset |
| `FALLIDO` | 3 intentos agotados, ya está en la DLQ | se ignora y se confirma el offset |

Se usa `PROCESANDO` + lease porque un `SET NX` plano tiene un hueco: si el pod muere después del
`SET` y antes de cobrar, la redelivery vería la clave y **nunca** cobraría. Con el lease, la
reserva abandonada se retoma.

## Matriz de decisiones

**¿Qué pasa si el consumidor cae después de cobrar y antes de confirmar el offset?**
Kafka no recibió el commit, así que reentrega el mensaje al reiniciar. Como la clave ya quedó en
`COMPLETADO` en Redis, `SET NX` falla, el consumidor ignora el evento y solo confirma el offset:
no hay segundo cobro. La entrega es *at-least-once* y el efecto es *exactly-once*.
Limitación honesta: si el pod muere entre publicar `PagoProcesado` y marcar `COMPLETADO` (ventana de
milisegundos), tras el lease se re-cobraría; cerrarlo del todo exigiría transacciones Kafka.

**¿Por qué el commit es manual y por mensaje?** Con `enable.auto.commit=false` el offset avanza solo
después de procesar; un commit automático podría confirmar un mensaje que aún no se cobró.

**¿Por qué reintentar 3 veces y enviar a DLQ?** Evita bloquear la partición con un mensaje
envenenado. En la DLQ se reenvían los bytes originales (siguen siendo Avro) con headers de error.

**Fallos de infraestructura** (Kafka/Redis caídos): no se confirma el offset, se hace `seek` al
mismo offset y se reintenta; la reserva se libera para no bloquear la redelivery.

## Operación y troubleshooting

| Situación | Qué se observa | Qué hacer |
|---|---|---|
| `kubectl rollout restart deployment/consumidor` a mitad | logs `[IDEMPOTENCIA] duplicado ignorado` | nada: es el comportamiento esperado |
| Se borran claves `idem:*` en Redis | un duplicado vuelve a cobrarse | es una limitación real: Redis usa AOF + PVC (sobrevive a borrar el pod) pero no protege contra un `DEL` explícito |
| Pod del broker eliminado | errores `[CONSUMER]` y reintentos; el offset no avanza | Strimzi lo recrea; el consumidor retoma solo |
| `KafkaTopic` borrado | el topic operator lo recrea desde el manifiesto (`kubectl apply -f k8s/03-kafka-topics.yaml`) | revisar `kubectl get kafkatopic` |
| Esquema incompatible | Apicurio responde HTTP 409 | revisar `scripts/test-esquemas.sh` |
| Mensaje que siempre falla | `[COBRO] intento 1/3 … 3/3` y `[DLQ]` | usar asiento `FAIL-*` para reproducirlo |

Comandos útiles:

```bash
kubectl -n ticketera logs deploy/consumidor -f
kubectl -n ticketera exec deploy/redis -- redis-cli KEYS 'idem:*'
kubectl -n ticketera exec deploy/redis -- redis-cli GET cobros:total
kubectl -n ticketera exec ticketera-kafka-dual-role-0 -- /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server localhost:9092 --describe --group pagos
```

## Evidencia de la prueba de duplicados

Salida real de `./scripts/test-duplicados.sh` en el clúster `kind` (`ticketera-cluster`). El consumidor
se reinició (`rollout restart`) cuando ya se habían enviado 37 de los 100 eventos:

```text
== Prueba de duplicados: 100 envíos de orden=orden-dup-1797476355 idem=idem-orden-dup-1797476355 ==
PagoProcesado en pagos.procesados antes: 0
   enviados hasta ahora: 37 -> kubectl rollout restart deployment/consumidor
deployment "consumidor" successfully rolled out
3) Envíos completados: 100

== Resultado ==
Eventos enviados ........................ 100
Redis idem:idem-orden-dup-1797476355 ..... COMPLETADO (TTL 86373s)
Redis cobros:count:idem-orden-dup-1797476355 ... 1
PagoProcesado nuevos en pagos.procesados  1
PASS: 100 eventos duplicados -> un solo cobro registrado.
```

### Evidencia de DLQ (asiento `FAIL-1`)

```text
[COBRO] intento 1/3 fallo para orden=orden-fail-1: pasarela de pago rechazó el cobro de orden-fail-1
[COBRO] intento 2/3 fallo ...
[COBRO] intento 3/3 fallo ...
[DLQ] orden=orden-fail-1 enviada a ordenes.dlq tras 3 intentos
ordenes.dlq:0:1          (offset final de la DLQ)
Redis idem:idem-fail-1 = FALLIDO
```

### Evidencia de evolución de esquema (productor v2 -> consumidor lector v1)

```text
orden publicada: ordenId=orden-v2-1 ... schema=2 particion=1 offset=100
[RECIBIDO] orden=orden-v2-1 idem=idem-v2-1 ... schemaId=3 (escrito con esquema v2, leido con lector v1)
[COBRO] orden=orden-v2-1 idem=idem-v2-1 cobrada y PagoProcesado publicado (intento 1)
```

## DLQ

Para reproducir: publicar con asiento `FAIL-1` (`productor publish --asiento=FAIL-1 ...`). Tras 3
intentos el mensaje aparece en `ordenes.dlq` con los headers `x-error`, `x-intentos`, `x-origen-*`.
