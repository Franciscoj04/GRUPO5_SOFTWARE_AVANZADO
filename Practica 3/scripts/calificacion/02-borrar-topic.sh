#!/usr/bin/env bash
# CASO: el auxiliar borra un recurso KafkaTopic.   Uso: ./02-borrar-topic.sh [ordenes.creadas|pagos.procesados|ordenes.dlq]
source "$(dirname "$0")/lib.sh"
TOPIC="${1:-ordenes.creadas}"

titulo "CASO 2: borrar el KafkaTopic $TOPIC"
explica "Qué debe explicarse: el Topic Operator borra también el tópico real en Kafka (se pierden sus mensajes)."
explica "El recurso es declarativo: se corrige re-aplicando k8s/03-kafka-topics.yaml."

paso "Estado previo"
k get kafkatopic "$TOPIC"

paso "Borrando el recurso"
cmd "kubectl -n $NAMESPACE delete kafkatopic $TOPIC"
k delete kafkatopic "$TOPIC" --wait=true
sleep 5
paso "Después de borrar:"
k get kafkatopic || true
k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-topics.sh" --bootstrap-server localhost:9092 --list 2>/dev/null | grep -E "^$TOPIC\$" \
  && explica "(aún aparece en el broker: la eliminación puede tardar unos segundos)" \
  || explica "el tópico ya no existe en el broker"

if [[ "$TOPIC" == "ordenes.creadas" ]]; then
  paso "Probando CrearOrden sin tópico (cuidado: auto.create.topics del broker podría recrearlo con 1 partición)"
  publicar "orden-sin-topic-$(date +%s)" >/dev/null 2>&1 \
    && explica "el productor logró publicar: el broker auto-creó el tópico (¡sin las 3 particiones!)" \
    || explica "(esperado) la publicación falla o queda reintentando"
fi

paso "CORRECCIÓN: re-aplicar el manifiesto declarativo"
cmd "kubectl apply -f k8s/03-kafka-topics.yaml"
kubectl apply -f "$PRACTICA_DIR/k8s/03-kafka-topics.yaml"
for _ in $(seq 1 60); do
  [[ "$(k get kafkatopic --no-headers 2>/dev/null | grep -c True)" -ge 3 ]] && break
  sleep 3
done
k get kafkatopic

PARTICIONES="$(k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-topics.sh" --bootstrap-server localhost:9092 --describe --topic "$TOPIC" 2>/dev/null | grep -o 'PartitionCount: *[0-9]*' | grep -o '[0-9]*$' || echo '?')"
echo "   particiones de $TOPIC: $PARTICIONES"
[[ "$TOPIC" == "ordenes.creadas" && "$PARTICIONES" != "3" ]] && falla "ordenes.creadas debe tener 3 particiones"

paso "Prueba de extremo a extremo"
ORDEN="orden-post-topic-$(date +%s)"
for _ in $(seq 1 15); do publicar "$ORDEN" B-1 75 >/dev/null 2>&1 && break; sleep 4; done
if esperar_clave "idem-$ORDEN" COMPLETADO 120; then ok "flujo recuperado: $ORDEN cobrada"; else falla "no se procesó; ver logs del consumidor"; fi

titulo "Cómo explicarlo"
explica "- Borrar el recurso K8s = borrar el tópico. Aplicar el YAML lo recrea con particiones/réplicas declaradas."
explica "- Si el consumidor perdió el tópico, el grupo 'pagos' reajusta offsets (auto.offset.reset=earliest)."
explica "- La idempotencia en Redis evita doble cobro si se reprocesan eventos."
