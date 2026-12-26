#!/usr/bin/env bash
# Demo 4: una imagen que no pasa el readiness probe se revierte sola.
# Uso: demo-4-readiness.sh [romper|arreglar]
source "$(dirname "$0")/lib.sh"
archivo=Practica5/services/catalogo/main.go; sello=$(date +%m%d%H%M%S)
case "${1:-romper}" in
  romper)
    rama="feature/demo-readiness-$sello"
    rama_con_cambio "$rama" "feat(catalogo): imagen que no pasa readiness (demostración)" "$archivo" 's/newServer\(cfg\.forceUnhealthy\)/newServer(true)/'
    pasos="2. En otra terminal: bash Practica5/scripts/calificacion/sondear-produccion.sh
3. El pod nuevo queda 0/1 y a los 4 minutos Helm revierte: helm history muestra \"Rollback to N\".
4. Después: demo-4-readiness.sh arreglar" ;;
  arreglar)
    rama="feature/arregla-readiness-$sello"
    rama_con_cambio "$rama" "fix(catalogo): restaura el health check" "$archivo" 's/newServer\(true\)/newServer(cfg.forceUnhealthy)/'
    pasos="2. El siguiente build de develop termina bien." ;;
  *) error "uso: $0 [romper|arreglar]" ;;
esac
printf '\n1. Abrir el PR hacia develop y unirlo: %s/compare/develop...%s?expand=1\n%s\n' "$(url_repo)" "$rama" "$pasos"
