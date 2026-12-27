#!/usr/bin/env bash
# Revisa que todo esté listo. Solo lectura: se puede ejecutar en cualquier momento.
source "$(dirname "$0")/lib.sh"
fallos=0
revisar() { local texto="$1"; shift; if "$@" >/dev/null 2>&1; then echo "  [ok]    $texto"; else echo "  [FALTA] $texto"; fallos=$((fallos + 1)); fi; }
puede()    { [ "$(k auth can-i "$@" --as=system:serviceaccount:jenkins:jenkins-deployer 2>/dev/null)" = yes ]; }
no_puede() { ! puede "$@"; }

titulo "Clúster y permisos ($CONTEXTO)"
revisar "el clúster responde" k get nodes
for n in jenkins staging produccion; do revisar "namespace $n" k get ns "$n"; done
for n in staging produccion; do revisar "Jenkins puede desplegar en $n" puede create deployments.apps -n "$n"; done
revisar "Jenkins NO puede desplegar en default" no_puede create deployments.apps -n default
revisar "Jenkins NO puede leer Secrets de produccion" no_puede get secrets -n produccion

titulo "Jenkins"
revisar "pod jenkins-0 listo" k wait pod/jenkins-0 -n jenkins --for=condition=Ready --timeout=5s
info=$(groovy <<G || true
def ids = com.cloudbees.plugins.credentials.SystemCredentialsProvider.instance.credentials*.id
['ghcr', 'k8s-deployer-token'].each { println "cred:\$it:\${ids.contains(it)}" }
def j = jenkins.model.Jenkins.get().getItem('$JOB')
println "job:\${j != null}"
j?.items?.each { b -> def r = b.lastBuild; println "build: \${URLDecoder.decode(b.name, 'UTF-8')} #\${r?.number} \${r == null ? 'sin ejecutar' : r.building ? 'EN CURSO' : r.result}" }
null
G
)
revisar "credencial ghcr" grep -q '^cred:ghcr:true' <<<"$info"
revisar "credencial k8s-deployer-token" grep -q '^cred:k8s-deployer-token:true' <<<"$info"
revisar "Multibranch Pipeline $JOB" grep -q '^job:true' <<<"$info"
grep '^build:' <<<"$info" | sed 's/^build:/  último build:/' || true

for n in staging produccion; do
  titulo "Ambiente $n"
  h list -n "$n" --all 2>/dev/null || true
  k get deploy -n "$n" -o custom-columns='SERVICIO:.metadata.name,LISTOS:.status.readyReplicas,DESEADOS:.spec.replicas,IMAGEN:.spec.template.spec.containers[0].image' 2>/dev/null || true
done

titulo "Resultado"
if [ "$fallos" = 0 ]; then echo "Todo listo."; else echo "Faltan $fallos puntos."; exit 1; fi
