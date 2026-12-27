#!/usr/bin/env bash
# Corrige los fallos del troubleshooting.
# Uso: fallo-corregir.sh <credencial [ghcr|cluster]|permisos|bloqueado [staging|produccion]|tag|jenkinsfile>
source "$(dirname "$0")/lib.sh"
AQUI=Practica5/scripts/calificacion
case "${1:-}" in
  credencial) bash "$AQUI/02-credenciales.sh" "${2:-cluster}" ;;
  permisos)
    tenia_sa=si; k get sa jenkins-deployer -n jenkins >/dev/null 2>&1 || tenia_sa=no
    k apply -f Practica5/infra/rbac.yaml
    # Si borraron la ServiceAccount, el token anterior ya no sirve.
    if [ "$tenia_sa" = no ]; then bash "$AQUI/02-credenciales.sh" cluster; fi
    for n in staging produccion; do echo "$n: $(k auth can-i create deployments.apps -n "$n" --as=system:serviceaccount:jenkins:jenkins-deployer)"; done ;;
  bloqueado)
    # Release en pending-*: el pod murió durante helm upgrade ("another operation is in progress").
    ambiente="${2:-staging}"; ambiente_valido "$ambiente"
    k get pods -n jenkins -l jenkins/jenkins-jenkins-agent=true --no-headers 2>/dev/null | grep . && confirmar "Hay agentes activos: si uno está desplegando, espere. ¿Continuar?"
    if [ -z "$(h list -n "$ambiente" --pending -q)" ]; then echo "$ambiente no está bloqueado"; h history "$RELEASE" -n "$ambiente" || true; exit 0; fi
    h history "$RELEASE" -n "$ambiente"
    buena=$(h history "$RELEASE" -n "$ambiente" --max 50 | grep -wE 'deployed' | grep -v pending | tail -1 | awk '{print $1}' || true)
    if [ -n "$buena" ]; then
      confirmar "¿Volver $ambiente a la revisión $buena, la última correcta?"
      h rollback "$RELEASE" "$buena" -n "$ambiente" --wait --timeout 4m
    else
      confirmar "La primera instalación quedó a medias. ¿Desinstalarla para que el siguiente build empiece limpio?"
      h uninstall "$RELEASE" -n "$ambiente" --wait
    fi
    h history "$RELEASE" -n "$ambiente" || true ;;
  tag)
    titulo "Tags escritos en los values por ambiente (no debería haber ninguno: los pone el pipeline)"
    grep -nE '^ *(tag|repository):' "$CHART"/values-staging.yaml "$CHART"/values-produccion.yaml || echo "ninguno"
    titulo "Pods con problemas"
    k get pods -A | grep -E 'ImagePull|ErrImage' || echo "ninguno"
    echo "Corrección: quitar esa línea del values, unir el cambio y dejar que corra el build." ;;
  jenkinsfile) bash "$AQUI/validar-jenkinsfile.sh"
    git fetch -q origin develop; titulo "Diferencias con develop"; git --no-pager diff origin/develop -- Practica5/Jenkinsfile ;;
  *) error "uso: $0 <credencial [ghcr|cluster]|permisos|bloqueado [ambiente]|tag|jenkinsfile>" ;;
esac
