#!/usr/bin/env bash
# Simula a Pagos y Notificaciones publicando sus eventos en Kafka en AVRO (Schema Registry) y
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
RED=$(docker inspect "$(docker compose ps -q monolito)" --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}')
docker build -q --target builder -t ticketera-pruebas . >/dev/null
docker rm -f ticketera-pub >/dev/null 2>&1
docker run -d --name ticketera-pub --network "$RED" -e KAFKA_BROKERS=kafka:9092 \
  -e SCHEMA_REGISTRY_URL=http://schema-registry:8081 ticketera-pruebas sleep 3600 >/dev/null
trap 'docker rm -f ticketera-pub >/dev/null 2>&1' EXIT
publicar() { # publicar <topico> <clave> <json>   (Avro; completa event_id/occurred_at)
  docker exec ticketera-pub /bin/publicar-evento "$1" "$2" "$3" >/dev/null 2>&1 || echo "  (error publicando $1)"; }
# Constructores de eventos completos según los .avsc
pago_ok()  { publicar PagoAprobado "$1" "{\"event_id\":\"$2\",\"pago_id\":\"p-$2\",\"orden_id\":\"$1\",\"monto_centavos\":12000,\"moneda\":\"GTQ\"}"; }
pago_no()  { publicar PagoRechazado "$1" "{\"event_id\":\"$2\",\"pago_id\":\"p-$2\",\"orden_id\":\"$1\",\"motivo\":\"$3\"}"; }
boleto()   { publicar BoletoEmitido "$1" "{\"event_id\":\"$2\",\"boleto_id\":\"b-$2\",\"orden_id\":\"$1\",\"evento_id\":\"$EV\",\"asiento_id\":\"$ASIENTO\",\"comprador_id\":\"u\",\"codigo_qr\":\"$3\"}"; }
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
pago_ok "$ORDEN" "$(python -c "import uuid;print(uuid.uuid4())")"
verificar "orden PAGADA" "$(q_orden)" PAGADA
verificar "reserva CONFIRMADA" "$(q_reserva)" CONFIRMADA
verificar "asiento VENDIDO" "$(q_asiento)" VENDIDO
boleto "$ORDEN" b1 "QR-$ORDEN"
verificar "orden COMPLETADA" "$(q_orden)" COMPLETADA
QR=$(grpc "$TC" ConsultarOrden "{\"orden_id\":\"$ORDEN\"}" | pj "d['orden']['codigoQr']")
[ "$QR" = "QR-$ORDEN" ] && echo "  OK    ConsultarOrden devuelve el código QR" || { echo "  FALLO QR ($QR)"; fallos=$((fallos+1)); }

echo "== 2. Compensación: PagoRechazado libera el asiento"
nueva_compra VIP FONDOS_INSUFICIENTES
verificar "asiento RESERVADO antes del rechazo" "$(q_asiento)" RESERVADO
pago_no "$ORDEN" r1 FONDOS_INSUFICIENTES
verificar "orden CANCELADA" "$(q_orden)" CANCELADA
verificar "reserva LIBERADA" "$(q_reserva)" LIBERADA
verificar "asiento LIBRE otra vez" "$(q_asiento)" LIBRE
verificar "motivo registrado" "select motivo_cancelacion from orders.ordenes where id='$ORDEN'" "PAGO_RECHAZADO:FONDOS_INSUFICIENTES"

echo "== 3. Eventos duplicados (x5) son idempotentes"
nueva_compra PLATEA TARJETA_OK
for i in 1 2 3 4 5; do pago_ok "$ORDEN" "dup-$i"; done
verificar "orden PAGADA" "$(q_orden)" PAGADA
for i in 1 2 3; do boleto "$ORDEN" "dupb-$i" QR-A; done
verificar "orden COMPLETADA con el primer QR" "select estado||':'||codigo_qr from orders.ordenes where id='$ORDEN'" "COMPLETADA:QR-A"

echo "== 4. BoletoEmitido llega ANTES que PagoAprobado (fuera de orden)"
nueva_compra PLATEA TARJETA_OK
boleto "$ORDEN" fo-b QR-FO
sleep 3
verificar "sigue PENDIENTE_PAGO (espera)" "$(q_orden)" PENDIENTE_PAGO
pago_ok "$ORDEN" fo-p
verificar "termina COMPLETADA sin intervención" "$(q_orden)" COMPLETADA

echo "== 5. Reserva vencida cancela la orden pendiente"
nueva_compra GENERAL TARJETA_OK
$PSQL "update inventory.reservas set expira_en = now() - interval '1 minute' where id='$RESERVA'" >/dev/null
verificar "reserva EXPIRADA (job)" "$(q_reserva)" EXPIRADA
verificar "asiento LIBRE" "$(q_asiento)" LIBRE
verificar "orden CANCELADA por RESERVA_EXPIRADA" "select estado||':'||motivo_cancelacion from orders.ordenes where id='$ORDEN'" "CANCELADA:RESERVA_EXPIRADA"

echo "== 6. Pago aprobado llega TARDE (la reserva ya expiró): no se resucita la orden"
pago_ok "$ORDEN" tarde
sleep 3
verificar "orden sigue CANCELADA y asiento LIBRE" "select (select estado from orders.ordenes where id='$ORDEN')||':'||(select estado from inventory.asientos where id='$ASIENTO')" "CANCELADA:LIBRE"

echo "== 7. Contrato: el Schema Registry tiene los 6 esquemas y rechaza eventos inválidos"
SUBJ=$(curl -s http://localhost:8081/subjects | python -c "import sys,json;print(len([x for x in json.load(sys.stdin) if x.endswith('-value')]))")
[ "$SUBJ" -ge 6 ] && echo "  OK    $SUBJ subjects registrados" || { echo "  FALLO subjects=$SUBJ"; fallos=$((fallos+1)); }
if docker exec ticketera-pub /bin/publicar-evento PagoRechazado x '{"orden_id":"x","motivo":"MAGIA"}' >/dev/null 2>&1; then
  echo "  FALLO se aceptó un evento que viola el esquema"; fallos=$((fallos+1)); else echo "  OK    evento inválido rechazado antes de publicarse"; fi
TOP=$(docker compose exec -T kafka kafka-console-consumer --bootstrap-server kafka:9092 --topic OrdenCreada --from-beginning --max-messages 1 --timeout-ms 8000 2>/dev/null | head -c 1 | xxd -p)
[ "$TOP" = "00" ] && echo "  OK    los mensajes de OrdenCreada empiezan con el byte mágico Confluent (0x00)" || echo "  AVISO primer byte: '$TOP'"

echo
[ "$fallos" -eq 0 ] && echo "SAGA OK: todas las verificaciones pasaron" || { echo "SAGA CON $fallos FALLO(S)"; exit 1; }
