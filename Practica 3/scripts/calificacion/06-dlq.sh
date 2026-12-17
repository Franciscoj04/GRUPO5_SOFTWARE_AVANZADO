#!/usr/bin/env bash
# CASO: mensaje que falla de forma repetida -> reintentos y ordenes.dlq.
source "$(dirname "$0")/lib.sh"

titulo "CASO 6: cobro que falla 3 veces -> ordenes.dlq"
explica "Qué debe explicarse: 3 intentos con backoff; luego los bytes originales (Avro) van a ordenes.dlq con headers"
explica "x-error / x-intentos / x-origen-*; la clave queda FALLIDO y el offset se confirma (no bloquea la partición)."

DLQ_ANTES="$(offsets_topico ordenes.dlq)"
ORDEN="orden-fail-$(date +%s)"
paso "Publicando $ORDEN con asiento FAIL-1 (la pasarela simulada siempre lo rechaza)"
publicar "$ORDEN" FAIL-1 99
esperar_clave "idem-$ORDEN" FALLIDO 60 || { falla "la clave no llegó a FALLIDO"; exit 1; }

paso "Logs del consumidor"
k logs deploy/consumidor --tail=100 | grep -E "$ORDEN" | cut -c1-210 | tail -6

DLQ_DESPUES="$(offsets_topico ordenes.dlq)"
echo "   ordenes.dlq: $DLQ_ANTES -> $DLQ_DESPUES"
[[ $((DLQ_DESPUES - DLQ_ANTES)) -eq 1 ]] && ok "exactamente 1 mensaje nuevo en la DLQ" || falla "se esperaba 1 mensaje nuevo en la DLQ"

paso "Contenido de la DLQ (headers legibles; el valor es Avro binario)"
k exec "$BROKER_POD" -- "$KAFKA_BIN/kafka-console-consumer.sh" --bootstrap-server localhost:9092 \
  --topic ordenes.dlq --from-beginning --timeout-ms 8000 \
  --property print.headers=true --property print.key=true 2>/dev/null \
  | tr -c '[:print:]\t\n' '.' | tail -3 | cut -c1-300 || true

titulo "Cómo explicarlo"
explica "- Reprocesar: corregir la causa y reenviar desde la DLQ con una nueva idempotencyKey (la anterior está FALLIDO)."
