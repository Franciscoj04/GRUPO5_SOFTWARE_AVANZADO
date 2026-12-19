#!/usr/bin/env bash
# CASO: el auxiliar borra las claves de idempotencia en Redis.
source "$(dirname "$0")/lib.sh"

titulo "CASO 3: borrar claves idem:* en Redis"
explica "Qué debe explicarse: la idempotencia depende de esas claves. Sin ellas un evento repetido VUELVE a cobrarse."

ORDEN="orden-redis-$(date +%s)"
IDEM="idem-$ORDEN"
paso "1) Orden normal: se cobra una vez"
publicar "$ORDEN" C-1 200
esperar_clave "$IDEM" COMPLETADO 90 || { falla "no se procesó"; exit 1; }
echo "   idem:$IDEM = $(redis GET "idem:$IDEM")   cobros:count = $(redis GET "cobros:count:$IDEM")"

paso "2) Reenvío del MISMO evento: debe ignorarse (duplicado)"
publicar "$ORDEN" C-1 200 "$IDEM" >/dev/null
sleep 5
echo "   cobros:count = $(redis GET "cobros:count:$IDEM")   (sigue en 1)"
k logs deploy/consumidor --tail=40 | grep "duplicado ignorado" | tail -1 | cut -c1-200 || true

paso "3) El auxiliar borra las claves"
cmd "redis-cli DEL idem:$IDEM    (o: redis-cli --scan --pattern 'idem:*' | xargs redis-cli DEL)"
redis DEL "idem:$IDEM" >/dev/null
echo "   claves idem:* restantes: $(redis --scan --pattern 'idem:*' | wc -l | tr -d ' ')"

paso "4) Se reenvía el mismo evento otra vez"
publicar "$ORDEN" C-1 200 "$IDEM" >/dev/null
sleep 8
COBROS="$(redis GET "cobros:count:$IDEM")"
echo "   cobros:count = $COBROS"
if [[ "$COBROS" == "2" ]]; then
  explica "Se produjo un SEGUNDO cobro: sin la clave, el consumidor no puede saber que ya cobró."
  explica "Esto confirma que la garantía vive en Redis (no en Kafka) y es la limitación a reconocer."
fi

paso "5) CORRECCIÓN: restaurar la protección y limpiar el contador de la demo"
cmd "redis-cli SET idem:<key> COMPLETADO EX 86400    (reponer claves de cobros ya hechos)"
redis SET "idem:$IDEM" COMPLETADO EX 86400 >/dev/null
redis DEL "cobros:count:$IDEM" >/dev/null
publicar "$ORDEN" C-1 200 "$IDEM" >/dev/null
sleep 5
echo "   idem:$IDEM = $(redis GET "idem:$IDEM")  -> el siguiente duplicado vuelve a ignorarse"
ok "protección restaurada"

titulo "Cómo explicarlo"
explica "- AOF + PVC protegen contra perder el pod de Redis, no contra un DEL explícito."
explica "- Mitigación real: reponer las claves desde pagos.procesados (cada PagoProcesado es un cobro hecho),"
explica "  restringir acceso a Redis, y TTL de 24 h acota la ventana de duplicados."
