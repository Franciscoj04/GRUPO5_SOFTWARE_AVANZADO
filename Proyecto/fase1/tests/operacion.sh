#!/usr/bin/env bash
# Prueba el bloque Operación con los consumidores reales de Pagos y Notificaciones.
# Requiere docker compose up -d --build y volúmenes inicializados.
set -euo pipefail

cd "$(dirname "$0")/.."
export MSYS_NO_PATHCONV=1

KC=${KEYCLOAK_URL:-http://localhost:8080}
EV=11111111-1111-4111-8111-111111111111
PSQL="docker compose exec -T postgres psql -U ticketera -d ticketera_db -tA -c"

pj() { python -c "import sys,json;d=json.load(sys.stdin);print(eval(sys.argv[1]))" "$1"; }
token() {
  curl -fsS -d client_id=ticketera-client -d grant_type=password -d username="$1" -d password=1234 \
    "$KC/realms/ticketera/protocol/openid-connect/token" | pj "d['access_token']"
}
grpc() {
  docker run --rm --add-host=host.docker.internal:host-gateway -v "$(pwd -W 2>/dev/null || pwd)/proto:/p" fullstorydev/grpcurl -plaintext -import-path /p -proto ticketera.proto \
    -H "authorization: Bearer $1" -d "$3" host.docker.internal:50051 "ticketera.TicketeraService/$2"
}
esperar() {
  local sql="$1" esperado="$2" segundos="$3" actual
  for _ in $(seq 1 "$segundos"); do
    actual=$(eval "$PSQL \"$sql\"" | tr -d '\r ')
    [ "$actual" = "$esperado" ] && return 0
    sleep 1
  done
  echo "esperaba '$esperado'; actual '$actual'" >&2
  return 1
}

TC=$(token comprador1)

nueva_compra() {
  local zona="$1" metodo="$2" datos
  datos=$(grpc "$TC" ObtenerDisponibilidad "{\"evento_id\":\"$EV\",\"zona_id\":\"$zona\",\"solo_libres\":true}")
  ASIENTO=$(echo "$datos" | pj "d['asientos'][0]['asientoId']")
  RESERVA=$(grpc "$TC" ReservarAsiento "{\"evento_id\":\"$EV\",\"asiento_id\":\"$ASIENTO\"}" | pj "d['reservaId']")
  ORDEN=$(grpc "$TC" CrearOrden "{\"reserva_id\":\"$RESERVA\",\"metodo_pago\":\"$metodo\"}" | pj "d['orden']['ordenId']")
}

nueva_compra VIP TARJETA_OK
esperar "select estado from orders.ordenes where id='$ORDEN'" COMPLETADA 30
esperar "select estado from payments.pagos where orden_id='$ORDEN'" APROBADO 30
esperar "select count(*) from notifications.boletos where orden_id='$ORDEN'" 1 30
esperar "select case when codigo_qr like 'data:image/png;base64,%' then 1 else 0 end from notifications.boletos where orden_id='$ORDEN'" 1 30
ORDEN_OK=$ORDEN
echo "OK compra exitosa con PagoAprobado y BoletoEmitido"

nueva_compra VIP FONDOS_INSUFICIENTES
esperar "select estado from orders.ordenes where id='$ORDEN'" CANCELADA 30
esperar "select estado from payments.pagos where orden_id='$ORDEN'" RECHAZADO 30
esperar "select estado from inventory.reservas where id='$RESERVA'" LIBERADA 30
esperar "select count(*) from notifications.boletos where orden_id='$ORDEN'" 0 20
esperar "select estado from notifications.ordenes_contexto where orden_id='$ORDEN'" PAGO_RECHAZADO 20
ORDEN_RECHAZADA=$ORDEN
echo "OK pago rechazado con compensación de Inventario"

# Se publica tres veces el mismo PagoAprobado después de vaciar Redis. La primera entrega prueba
# la barrera persistente de Notificaciones; las siguientes prueban la deduplicación Redis.
RED=$(docker inspect "$(docker compose ps -q monolito)" --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}')
docker build -q --target builder -t ticketera-pruebas . >/dev/null
docker rm -f ticketera-pub >/dev/null 2>&1 || true
docker run -d --name ticketera-pub --network "$RED" -e KAFKA_BROKERS=kafka:9092 \
  -e SCHEMA_REGISTRY_URL=http://schema-registry:8081 ticketera-pruebas sleep 3600 >/dev/null
trap 'docker rm -f ticketera-pub >/dev/null 2>&1 || true' EXIT
docker compose exec -T redis redis-cli FLUSHDB >/dev/null
docker exec ticketera-pub /bin/publicar-evento PagoAprobado "$ORDEN_RECHAZADA" \
  "{\"event_id\":\"operacion-pago-tardio\",\"pago_id\":\"p-tardio\",\"orden_id\":\"$ORDEN_RECHAZADA\",\"monto_centavos\":12000,\"moneda\":\"GTQ\"}" >/dev/null
esperar "select count(*) from notifications.boletos where orden_id='$ORDEN_RECHAZADA'" 0 20
echo "OK pago aprobado tardío no genera boleto para orden cancelada"
for _ in 1 2 3; do
  docker exec ticketera-pub /bin/publicar-evento PagoAprobado "$ORDEN_OK" \
    "{\"event_id\":\"operacion-duplicado-1\",\"pago_id\":\"p-duplicado\",\"orden_id\":\"$ORDEN_OK\",\"monto_centavos\":12000,\"moneda\":\"GTQ\"}" >/dev/null
done
esperar "select count(*) from notifications.boletos where orden_id='$ORDEN_OK'" 1 20
echo "OK Redis vacío y eventos duplicados sin boleto adicional"

echo "OPERACION OK"
