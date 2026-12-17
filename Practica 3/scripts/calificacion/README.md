# Scripts para la calificación (troubleshooting en vivo)

Cada script provoca una falla, muestra lo que se observa, la corrige y verifica que el flujo
quedó sano, e imprime al final **cómo explicarlo**. Se ejecutan con el clúster y `install.sh` listos.

```bash
cd "Practica 3/scripts/calificacion"
bash menu.sh            # menú interactivo
bash menu.sh 3          # ejecutar el caso 3 directamente
bash 00-estado.sh       # diagnóstico: úsalo antes y después de cada caso
```

| # | Script | El auxiliar… | Qué se debe poder explicar |
|---|---|---|---|
| 0 | `00-estado.sh` | — | pods, tópicos, lag del grupo `pagos`, claves en Redis, regla `BACKWARD` |
| 1 | `01-matar-broker.sh` | elimina el pod del broker | Strimzi lo recrea; con almacenamiento `ephemeral` se pierden mensajes y offsets; Redis conserva las claves |
| 2 | `02-borrar-topic.sh [tópico]` | borra un `KafkaTopic` | el Topic Operator borra el tópico real; se corrige con `kubectl apply -f k8s/03-kafka-topics.yaml` |
| 3 | `03-borrar-claves-redis.sh` | borra claves `idem:*` | sin la clave el duplicado SÍ se cobra otra vez: la garantía vive en Redis; se repone la clave |
| 4 | `04-reiniciar-consumidor-medio.sh` | mata el consumidor a mitad de un cobro | el offset no se confirmó; la clave queda `PROCESANDO`; el pod nuevo espera el lease (30 s), retoma y cobra una vez |
| 5 | `05-esquema-incompatible.sh` | registra un esquema incompatible | HTTP 409 por la regla `BACKWARD` (tipo cambiado, campo sin default); la v2 compatible sí pasa |
| 6 | `06-dlq.sh` | manda un mensaje que siempre falla | 3 intentos, bytes originales a `ordenes.dlq` con headers, clave `FALLIDO`, offset confirmado |
| — | `../test-duplicados.sh` | pide la prueba de duplicados | 100 envíos + reinicio → un solo cobro |
| — | `../test-esquemas.sh` | pide la evolución de esquema | v1 → v2 compatible y rechazo incompatible |

## Comandos manuales útiles (por si piden hacerlo a mano)

```bash
kubectl -n ticketera get pods,kafkatopic
kubectl -n ticketera logs deploy/consumidor -f
kubectl -n ticketera delete pod ticketera-kafka-dual-role-0
kubectl -n ticketera delete kafkatopic ordenes.creadas && kubectl apply -f k8s/03-kafka-topics.yaml
kubectl -n ticketera exec deploy/redis -- redis-cli --scan --pattern 'idem:*'
kubectl -n ticketera exec deploy/redis -- redis-cli DEL idem:<key>
kubectl -n ticketera rollout restart deployment/consumidor
kubectl -n ticketera exec ticketera-kafka-dual-role-0 -- /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server localhost:9092 --describe --group pagos
# regla de compatibilidad real (ccompat /config siempre dice NONE):
kubectl -n ticketera port-forward svc/apicurio-registry 8080:8080 &
curl localhost:8080/apis/registry/v3/admin/rules/COMPATIBILITY
```

## Notas

- Variables: `NAMESPACE`, `BROKER_POD`, `KAFKA_BIN`, `REGISTRY_PORT` (valores por defecto en `lib.sh`).
- En Windows (Git Bash) funcionan sin cambios; `lib.sh` evita la reescritura de rutas de Git Bash.
- El caso 4 cambia temporalmente `COBRO_DELAY_MS` del consumidor y lo restaura al terminar
  (provoca un reinicio del consumidor).
- El caso 3 deja el contador `cobros:count` de la orden de la demo en 0 y la clave en `COMPLETADO`.
- Si algo queda raro, `kubectl apply -f k8s/` o repetir `install.sh` es seguro (es declarativo).
