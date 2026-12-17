#!/usr/bin/env bash
# CASO: el auxiliar intenta registrar un esquema incompatible en Apicurio.
source "$(dirname "$0")/lib.sh"
SUBJECT="OrdenCreada-value"
V1="$PRACTICA_DIR/schemas/OrdenCreada.avsc"
V2="$PRACTICA_DIR/schemas/OrdenCreada_v2.avsc"

titulo "CASO 5: registrar un esquema incompatible (regla BACKWARD)"
explica "Qué debe explicarse: la regla global BACKWARD exige que el esquema nuevo pueda LEER datos escritos con el anterior."
registry_pf

paso "Regla de compatibilidad vigente"
curl -sS "http://127.0.0.1:${REGISTRY_PORT}/apis/registry/v3/admin/rules/COMPATIBILITY"; echo
paso "Versiones registradas del subject $SUBJECT"
curl -sS "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/subjects/${SUBJECT}/versions"; echo

FALLOS=0
rechazo() {  # <descripción> <esquema>
  local salida; salida="$(registrar_schema "$SUBJECT" "$2")"
  echo "   $salida" | cut -c1-260
  if [[ "$salida" == *"[HTTP 409]"* ]]; then ok "RECHAZADO (409) -> $1"; else falla "NO fue rechazado: $1"; FALLOS=$((FALLOS+1)); fi
}

paso "A) Cambiar el tipo de monto: double -> string"
rechazo "monto double->string" "$(schema_compacto "$V1" | sed 's/"name": *"monto", *"type": *"double"/"name": "monto", "type": "string"/')"

paso "B) Agregar un campo OBLIGATORIO sin valor por defecto"
rechazo "campo nuevo sin default" "$(schema_compacto "$V1" | sed 's/\] *}[[:space:]]*$/, { "name": "canal", "type": "string" } ] }/')"

paso "C) Cambiar el tipo de idempotencyKey: string -> int"
rechazo "idempotencyKey string->int" "$(schema_compacto "$V1" | sed 's/"name": *"idempotencyKey", *"type": *"string"/"name": "idempotencyKey", "type": "int"/')"

paso "D) CONTRASTE: el cambio COMPATIBLE (v2, campo opcional con default null) sí se acepta"
SALIDA="$(registrar_schema "$SUBJECT" "$(schema_compacto "$V2")")"
echo "   $SALIDA" | cut -c1-200
[[ "$SALIDA" == *"[HTTP 200]"* || "$SALIDA" == *"[HTTP 201]"* ]] && ok "v2 compatible aceptada" || { falla "v2 debería aceptarse"; FALLOS=$((FALLOS+1)); }

paso "Versiones tras el intento (los rechazos no crean versiones; solo la v2 compatible de D puede agregar una)"
curl -sS "http://127.0.0.1:${REGISTRY_PORT}/apis/ccompat/v7/subjects/${SUBJECT}/versions"; echo

titulo "Cómo explicarlo"
explica "- Los rechazos HTTP 409 protegen a los consumidores que ya leen el contrato: el productor no puede romperlos."
explica "- Agregar campos con default (v2) es BACKWARD: el consumidor v1 sigue leyendo (lo demuestra el consumidor)."
explica "- Para un cambio realmente incompatible: crear un subject/tópico nuevo o migrar consumidores primero."
[[ "$FALLOS" -eq 0 ]] || exit 1
