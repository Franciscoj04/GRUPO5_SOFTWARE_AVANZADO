#!/usr/bin/env bash
# Diagnóstico rápido del sistema completo. Úsalo antes y después de cada caso.
source "$(dirname "$0")/lib.sh"

titulo "Pods"
k get pods

titulo "KafkaTopic (deben estar READY=True, ordenes.creadas con 3 particiones)"
k get kafkatopic

titulo "Consumer group 'pagos' (offsets y LAG)"
k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-consumer-groups.sh" --bootstrap-server localhost:9092 --describe --group pagos 2>&1 | head -12 || true

titulo "Mensajes publicados por tópico (offset final)"
for t in ordenes.creadas pagos.procesados ordenes.dlq; do
  printf '   %-18s %s\n' "$t" "$(offsets_topico "$t")"
done

titulo "Redis"
echo "   claves idem:*  : $(redis --scan --pattern 'idem:*' | wc -l | tr -d ' ')"
echo "   cobros:total   : $(redis GET cobros:total)"
echo "   appendonly     : $(redis CONFIG GET appendonly | tail -1)"

titulo "Apicurio: regla global de compatibilidad (API nativa v3; ccompat /config siempre dice NONE)"
registry_pf && curl -sS "http://127.0.0.1:${REGISTRY_PORT}/apis/registry/v3/admin/rules/COMPATIBILITY"; echo

titulo "Últimas líneas relevantes del consumidor"
k logs deploy/consumidor --tail=200 2>/dev/null | grep -E '\[(COBRO|DLQ|IDEMPOTENCIA|CONSUMER|RECIBIDO)\]' | cut -c1-200 | tail -8 || true
