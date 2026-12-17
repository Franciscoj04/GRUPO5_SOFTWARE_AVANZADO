#!/usr/bin/env bash
# CASO: el auxiliar reinicia (mata) el consumidor a mitad del procesamiento.
source "$(dirname "$0")/lib.sh"

titulo "CASO 4: matar el consumidor a mitad de un cobro"
explica "Qué debe explicarse: el offset NO se confirmó (commit manual), así que Kafka reentrega el mensaje."
explica "La clave en Redis quedó PROCESANDO: el nuevo pod espera el lease (30 s), la retoma y cobra UNA vez."

ORIGINAL_DELAY="$(k get deploy/consumidor -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="COBRO_DELAY_MS")].value}')"
ORIGINAL_DELAY="${ORIGINAL_DELAY:-200}"
restaurar() { k set env deploy/consumidor "COBRO_DELAY_MS=$ORIGINAL_DELAY" >/dev/null 2>&1 || true; }
trap 'restaurar; cleanup_lib' EXIT

paso "Alargando el cobro a 20 s para tener tiempo de matar el pod (se restaura al final)"
k set env deploy/consumidor COBRO_DELAY_MS=20000 >/dev/null
k rollout status deploy/consumidor --timeout=180s >/dev/null
sleep 10   # que el consumidor se una al grupo y reciba particiones

ORDEN="orden-crash-$(date +%s)"
IDEM="idem-$ORDEN"
paso "Publicando $ORDEN"
publicar "$ORDEN" E-1 300
paso "Esperando a que el consumidor reserve la clave (PROCESANDO)..."
for _ in $(seq 1 40); do
  [[ "$(redis GET "idem:$IDEM")" == PROCESANDO* ]] && break
  sleep 1
done
echo "   idem:$IDEM = $(redis GET "idem:$IDEM")"

paso "Matando el pod del consumidor en pleno cobro (sin gracia)"
cmd "kubectl -n $NAMESPACE delete pod -l app=consumidor --grace-period=0 --force"
k delete pod -l app=consumidor --grace-period=0 --force >/dev/null 2>&1
echo "   cobros:count tras la muerte = $(redis GET "cobros:count:$IDEM") (vacío = ningún cobro registrado)"

paso "Esperando al pod nuevo: ve PROCESANDO, espera el lease y retoma el cobro"
k rollout status deploy/consumidor --timeout=180s >/dev/null || true
if esperar_clave "$IDEM" COMPLETADO 150; then
  ok "estado final COMPLETADO"
else
  falla "no se completó; revisar logs"; exit 1
fi
COBROS="$(redis GET "cobros:count:$IDEM")"
echo "   cobros:count = $COBROS"
k logs deploy/consumidor --tail=80 | grep -E "IDEMPOTENCIA|COBRO|RECIBIDO" | cut -c1-210 | tail -6 || true
[[ "$COBROS" == "1" ]] && ok "un solo cobro pese al crash" || falla "cobros distintos de 1"

titulo "Cómo explicarlo"
explica "- Si el crash ocurre DESPUÉS de cobrar y publicar: la clave queda COMPLETADO -> la reentrega se ignora."
explica "- Si ocurre ANTES de terminar: la clave queda PROCESANDO -> tras el lease se retoma (por eso no es SET NX plano)."
explica "- En ambos casos el offset solo avanza tras procesar: ningún mensaje se pierde."
