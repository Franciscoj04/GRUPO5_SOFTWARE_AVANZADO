#!/usr/bin/env bash
# Compra un boleto, lee su QR real y lo escanea: admitido, repetido y alterado.   ./qr.sh
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
titulo "Compra por https://$PUBLIC_HOST"; S="$(comprar)" || { echo "$S"; mal "La compra falló"; exit 1; }; echo "$S"
O="$(sed -n 's/.*orden=//p' <<<"$S" | tr -d '\r')"
QR="$(psql_mon -c "select split_part(codigo_qr,',',2) from notifications.boletos where orden_id='$O'" \
  | kubectl -n $APP run "lector-qr-$RANDOM" --rm -i -q --restart=Never --image=alpine:3.22 -- sh -c 'apk add -q --no-cache zbar imagemagick >/dev/null 2>&1; base64 -d >/q.png; magick /q.png /q.pnm; zbarimg -q --raw /q.pnm 2>/dev/null' 2>/dev/null | grep -ao 'TKT1[A-Za-z0-9._=-]*' | head -1)"
[ -n "$QR" ] || { mal "No se pudo leer el QR (pod lector-qr en $APP)"; exit 1; }
esperar() { local r; r="$(comprar --validar "$1" 2>&1)"; grep -q "$2" <<<"$r" && ok "$3: $r" || mal "$3: $r"; }
titulo "Validación en la entrada"
esperar "$QR" ADMITIDO "Primer escaneo"; esperar "$QR" "ya usado" "Segundo escaneo"; esperar "${QR}x" invalido "QR alterado"
exit "$((${FALLAS:-0} > 0))"
