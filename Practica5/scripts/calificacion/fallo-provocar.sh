#!/usr/bin/env bash
# Provoca los fallos del troubleshooting, para practicar.
# Uso: fallo-provocar.sh <credencial|pod|permisos|tag|jenkinsfile>
source "$(dirname "$0")/lib.sh"
case "${1:-}" in
  credencial)
    id="${2:-k8s-deployer-token}"; [[ "$id" == ghcr || "$id" == k8s-deployer-token ]] || error "credencial: ghcr o k8s-deployer-token"
    [ "$id" = ghcr ] && echo "Aviso: para restaurar ghcr hará falta el token de GitHub."
    confirmar "¿Borrar la credencial $id de Jenkins?"
    groovy <<G
def p = com.cloudbees.plugins.credentials.SystemCredentialsProvider.instance
p.credentials.findAll { it.id == '$id' }.each { p.store.removeCredentials(com.cloudbees.plugins.credentials.domains.Domain.global(), it) }
println 'Borrada: $id. El próximo build que la use falla con: Could not find credentials entry with ID'
null
G
    ;;
  pod)
    pods=$(k get pods -n jenkins -l jenkins/jenkins-jenkins-agent=true -o name)
    [ -n "$pods" ] || error "no hay ningún build en curso: use primero lanzar-build.sh develop todo"
    echo "$pods"; confirmar "¿Eliminar estos pods agentes?"
    k delete $pods -n jenkins --wait=false
    echo "El build termina en ABORTED con: Agent was removed" ;;
  permisos)
    confirmar "¿Quitar a Jenkins los permisos en staging?"
    k delete rolebinding jenkins-helm-deployer -n staging
    echo "El próximo despliegue en staging falla con: configmaps is forbidden" ;;
  tag)
    h status "$RELEASE" -n staging >/dev/null || error "staging aún no tiene un despliegue"
    confirmar "¿Desplegar en staging un tag inexistente? Helm revierte solo en 1 minuto"
    ( sleep 25; k get pods -n staging ) &
    h upgrade "$RELEASE" "$CHART" -n staging --reuse-values --set-string services.notificaciones.image.tag=noexiste --atomic --timeout 1m || true
    wait; h history "$RELEASE" -n staging ;;
  jenkinsfile)
    rama="demo/jenkinsfile-roto-$(date +%m%d%H%M%S)"
    rama_con_cambio "$rama" "ci: Jenkinsfile roto para practicar" Practica5/Jenkinsfile 's/^  agent none$/  agentt none/'
    echo "En un minuto falla con: Undefined section \"agentt\". Borrar la rama: git push origin --delete $rama && git branch -D $rama" ;;
  *) error "uso: $0 <credencial [id]|pod|permisos|tag|jenkinsfile>" ;;
esac
