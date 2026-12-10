#!/usr/bin/env bash
# Simula a Pagos y Notificaciones publicando sus eventos en Kafka (JSON, como el Outbox actual) y
# verifica que el orquestador de la Saga (Órdenes) reacciona bien. Sirve mientras esos módulos no existan,
# y como prueba de eventos duplicados / fuera de orden. Requiere `docker compose up -d`.
set -uo pipefail
cd "$(dirname "$0")/.."
export MSYS_NO_PATHCONV=1

KC=${KEYCLOAK_URL:-http://localhost:8080}
EV=11111111-1111-4111-8111-111111111111
PSQL="docker compose exec -T postgres psql -U ticketera -d ticketera_db -tA -c"
fallos=0

pj() { python -c "import sys,json;d=json.load(sys.stdin);print(eval(sys.argv[1]))" "$1"; }
token() { curl -s -d client_id=ticketera-client -d grant_type=password -d username="$1" -d password=1234 \
  "$KC/realms/ticketera/protocol/openid-connect/token" | pj "d['access_token']"; }
grpc() { # grpc <token> <metodo> <json>
  docker run --rm -v "$(pwd -W 2>/dev/null || pwd)/proto:/p" fullstorydev/grpcurl -plaintext -import-path /p -proto ticketera.proto \
    -H "authorization: Bearer $1" -d "$3" host.docker.internal:50051 "ticketera.TicketeraService/$2" 2>&1; }
publicar() { # publicar <topico> <clave> <json>
  printf '%s|%s\n' "$2" "$3" | docker compose exec -T kafka kafka-console-producer --bootstrap-server kafka:9092 \
    --topic "$1" --property parse.key=true --property key.separator='|' >/dev/null 2>&1; }
esperar() { # esperar <sql> <esperado> <segundos>
  for _ in $(seq 1 "$3"); do [ "$($PSQL "$1" | tr -d '\r')" = "$2" ] && return 0; sleep 1; done; return 1; }
verificar() { # verificar <descripcion> <sql> <esperado>
  if esperar "$2" "$3" 15; then echo "  OK    $1"; else echo "  FALLO $1 (esperado '$3', actual '$($PSQL "$2" | tr -d '\r')')"; fallos=$((fallos+1)); fi; }

TC=$(token comprador1)
# nueva_compra <zona> <metodo> -> deja ORDEN, RESERVA, ASIENTO
nueva_compra() {
  local d; d=$(grpc "$TC" ObtenerDisponibilidad "{\"evento_id\":\"$EV\",\"zona_id\":\"$1\",\"solo_libres\":true}")
  ASIENTO=$(echo "$d" | pj "d['asientos'][0]['asientoId']")
  RESERVA=$(grpc "$TC" ReservarAsiento "{\"evento_id\":\"$EV\",\"asiento_id\":\"$ASIENTO\"}" | pj "d['reservaId']")
  ORDEN=$(grpc "$TC" CrearOrden "{\"reserva_id\":\"$RESERVA\",\"metodo_pago\":\"$2\"}" | pj "d['orden']['ordenId']")
}
q_orden() { echo "select estado from orders.ordenes where id='$ORDEN'"; }
q_asiento() { echo "select estado from inventory.asientos where id='$ASIENTO'"; }
q_reserva() { echo "select estado from inventory.reservas where id='$RESERVA'"; }

echo "== 1. Camino feliz: PagoAprobado -> BoletoEmitido"
nueva_compra VIP TARJETA_OK
verificar "orden nace PENDIENTE_PAGO" "$(q_orden)" PENDIENTE_PAGO
publicar PagoAprobado "$ORDEN" "{\"event_id\":\"$(python -c "import uuid;print(uuid.uuid4())")\",\"orden_id\":\"$ORDEN\"}"
verificar "orden PAGADA" "$(q_orden)" PAGADA
verificar "reserva CONFIRMADA" "$(q_reserva)" CONFIRMADA
verificar "asiento VENDIDO" "$(q_asiento)" VENDIDO
publicar BoletoEmitido "$ORDEN" "{\"event_id\":\"b1\",\"orden_id\":\"$ORDEN\",\"codigo_qr\":\"QR-$ORDEN\"}"
verificar "orden COMPLETADA" "$(q_orden)" COMPLETADA
QR=$(grpc "$TC" ConsultarOrden "{\"orden_id\":\"$ORDEN\"}" | pj "d['orden']['codigoQr']")
[ "$QR" = "QR-$ORDEN" ] && echo "  OK    ConsultarOrden devuelve el código QR" || { echo "  FALLO QR ($QR)"; fallos=$((fallos+1)); }

echo "== 2. Compensación: PagoRechazado libera el asiento"
nueva_compra VIP FONDOS_INSUFICIENTES
verificar "asiento RESERVADO antes del rechazo" "$(q_asiento)" RESERVADO
publicar PagoRechazado "$ORDEN" "{\"event_id\":\"r1\",\"orden_id\":\"$ORDEN\",\"motivo\":\"FONDOS_INSUFICIENTES\"}"
verificar "orden CANCELADA" "$(q_orden)" CANCELADA
verificar "reserva LIBERADA" "$(q_reserva)" LIBERADA
verificar "asiento LIBRE otra vez" "$(q_asiento)" LIBRE
verificar "motivo registrado" "select motivo_cancelacion from orders.ordenes where id='$ORDEN'" "PAGO_RECHAZADO:FONDOS_INSUFICIENTES"

echo "== 3. Eventos duplicados (x5) son idempotentes"
nueva_compra PLATEA TARJETA_OK
for i in 1 2 3 4 5; do publicar PagoAprobado "$ORDEN" "{\"event_id\":\"dup-$i\",\"orden_id\":\"$ORDEN\"}"; done
verificar "orden PAGADA" "$(q_orden)" PAGADA
for i in 1 2 3; do publicar BoletoEmitido "$ORDEN" "{\"event_id\":\"dupb-$i\",\"orden_id\":\"$ORDEN\",\"codigo_qr\":\"QR-A\"}"; done
verificar "orden COMPLETADA con el primer QR" "select estado||':'||codigo_qr from orders.ordenes where id='$ORDEN'" "COMPLETADA:QR-A"

echo "== 4. BoletoEmitido llega ANTES que PagoAprobado (fuera de orden)"
nueva_compra PLATEA TARJETA_OK
publicar BoletoEmitido "$ORDEN" "{\"event_id\":\"fo-b\",\"orden_id\":\"$ORDEN\",\"codigo_qr\":\"QR-FO\"}"
sleep 3
verificar "sigue PENDIENTE_PAGO (espera)" "$(q_orden)" PENDIENTE_PAGO
publicar PagoAprobado "$ORDEN" "{\"event_id\":\"fo-p\",\"orden_id\":\"$ORDEN\"}"
verificar "termina COMPLETADA sin intervención" "$(q_orden)" COMPLETADA

echo "== 5. Reserva vencida cancela la orden pendiente"
nueva_compra GENERAL TARJETA_OK
$PSQL "update inventory.reservas set expira_en = now() - interval '1 minute' where id='$RESERVA'" >/dev/null
verificar "reserva EXPIRADA (job)" "$(q_reserva)" EXPIRADA
verificar "asiento LIBRE" "$(q_asiento)" LIBRE
verificar "orden CANCELADA por RESERVA_EXPIRADA" "select estado||':'||motivo_cancelacion from orders.ordenes where id='$ORDEN'" "CANCELADA:RESERVA_EXPIRADA"

echo "== 6. Pago aprobado llega TARDE (la reserva ya expiró): no se resucita la orden"
publicar PagoAprobado "$ORDEN" "{\"event_id\":\"tarde\",\"orden_id\":\"$ORDEN\"}"
sleep 3
verificar "orden sigue CANCELADA y asiento LIBRE" "select (select estado from orders.ordenes where id='$ORDEN')||':'||(select estado from inventory.asientos where id='$ASIENTO')" "CANCELADA:LIBRE"

echo
[ "$fallos" -eq 0 ] && echo "SAGA OK: todas las verificaciones pasaron" || { echo "SAGA CON $fallos FALLO(S)"; exit 1; }
