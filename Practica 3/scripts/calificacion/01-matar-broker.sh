#!/usr/bin/env bash
# CASO: el auxiliar elimina el pod del broker de Kafka.
source "$(dirname "$0")/lib.sh"

titulo "CASO 1: eliminar el pod del broker ($BROKER_POD)"
explica "Qué debe explicarse: Strimzi (StrimziPodSet) recrea el pod solo. Mientras tanto el productor"
explica "no puede publicar (CrearOrden responde Unavailable) y el consumidor reintenta SIN confirmar offsets."

paso "Estado previo"
k get pods | grep -E 'kafka|consumidor|productor' || true
ANTES="$(offsets_topico pagos.procesados)"

paso "Eliminando el pod del broker"
cmd "kubectl -n $NAMESPACE delete pod $BROKER_POD"
k delete pod "$BROKER_POD" --wait=false
sleep 8
paso "Mientras está caído: el productor no puede publicar"
publicar "orden-broker-caido-$(date +%s)" || explica "(esperado) CrearOrden falló: el broker no responde"

esperar_broker || { falla "el broker no volvió"; exit 1; }
ok "broker Ready de nuevo"

paso "Esperando a que los tópicos estén Ready"
for _ in $(seq 1 60); do
  [[ "$(k get kafkatopic --no-headers 2>/dev/null | grep -c True)" -ge 3 ]] && break
  sleep 3
done
k get kafkatopic

paso "Comprobando que el flujo se recuperó (nueva orden de extremo a extremo)"
ORDEN="orden-post-broker-$(date +%s)"
for i in $(seq 1 20); do
  publicar "$ORDEN" A-9 50 >/dev/null 2>&1 && break
  sleep 5
done
if esperar_clave "idem-$ORDEN" COMPLETADO 120; then
  ok "la orden $ORDEN fue cobrada tras la recuperación"
else
  falla "no se procesó. Revisar: kubectl -n $NAMESPACE logs deploy/consumidor --tail=50"
  exit 1
fi

titulo "Cómo explicarlo"
explica "- El broker usa almacenamiento 'ephemeral': al borrar el pod se pierden los datos de los tópicos"
explica "  (y los offsets del grupo). Strimzi recrea el pod y el Topic Operator recrea los KafkaTopic."
explica "- Redis conserva las claves idem:*, así que un evento reenviado no se cobra dos veces."
explica "- En producción se usarían volúmenes persistentes y replicas>=3 con min.insync.replicas=2."
