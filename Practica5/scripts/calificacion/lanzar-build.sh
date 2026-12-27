#!/usr/bin/env bash
# Lanza un build sin esperar un commit. Uso: lanzar-build.sh <develop|main|demo/...> [todo]
# "todo" activa CONSTRUIR_TODO: construye y despliega ambos servicios aunque no hayan cambiado.
source "$(dirname "$0")/lib.sh"
rama="${1:?uso: $0 <rama> [todo]}"
[[ "$rama" =~ ^[A-Za-z0-9/_.-]+$ ]] || error "nombre de rama inválido"
todo=false; [ "${2:-}" = todo ] && todo=true
groovy <<G
def b = jenkins.model.Jenkins.get().getItem('$JOB')?.items?.find { URLDecoder.decode(it.name, 'UTF-8') == '$rama' }
if (!b) { println 'Jenkins todavía no conoce la rama $rama (¿tiene Practica5/Jenkinsfile?)'; return }
b.scheduleBuild2(0, new hudson.model.CauseAction(new hudson.model.Cause.UserIdCause()), new hudson.model.ParametersAction(new hudson.model.BooleanParameterValue('CONSTRUIR_TODO', $todo)))
println 'Build en cola: $rama (CONSTRUIR_TODO=$todo)'
null
G
