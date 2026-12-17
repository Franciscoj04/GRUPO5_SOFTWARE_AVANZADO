#!/usr/bin/env bash
# Menú para la calificación. Uso: ./menu.sh [número]   (sin argumento muestra el menú)
DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

opciones=(
  "00-estado.sh|Diagnóstico general (pods, tópicos, lag, Redis, registry)"
  "01-matar-broker.sh|Eliminar el pod del broker de Kafka"
  "02-borrar-topic.sh|Borrar un recurso KafkaTopic (arg: nombre del tópico)"
  "03-borrar-claves-redis.sh|Borrar claves de idempotencia en Redis"
  "04-reiniciar-consumidor-medio.sh|Matar el consumidor a mitad de un cobro"
  "05-esquema-incompatible.sh|Registrar esquemas incompatibles en Apicurio"
  "06-dlq.sh|Cobro que falla 3 veces -> ordenes.dlq"
  "../test-duplicados.sh|Prueba de duplicados: 100 envíos + reinicio -> un cobro"
  "../test-esquemas.sh|Evolución de esquema v1 -> v2 + rechazo incompatible"
)

mostrar() {
  echo "Casos de calificación:"
  local i=0
  for o in "${opciones[@]}"; do printf '  %d) %s\n' "$i" "${o#*|}"; i=$((i+1)); done
}

ejecutar() {
  local o="${opciones[$1]:-}"
  [[ -n "$o" ]] || { echo "opción inválida"; return 1; }
  shift
  bash "$DIR/${o%%|*}" "$@"
}

if [[ $# -ge 1 ]]; then ejecutar "$@"; exit; fi
mostrar
read -r -p "Número (q para salir): " n
[[ "$n" == "q" ]] || ejecutar "$n"
