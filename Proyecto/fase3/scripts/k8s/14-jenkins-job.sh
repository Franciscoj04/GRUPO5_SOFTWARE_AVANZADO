#!/usr/bin/env bash
# Crea o actualiza el job Pipeline 'ticketera-fase3' (Pipeline from SCM -> Proyecto/fase3/Jenkinsfile).
# Uso: BRANCH=develop ./14-jenkins-job.sh     Con CONSTRUIR=1 también lanza una ejecución.
set -euo pipefail
BRANCH="${BRANCH:-develop}"; JOB=ticketera-fase3; J=http://localhost:18080
REPO="${REPO_URL:-https://github.com/Franciscoj04/GRUPO5_SOFTWARE_AVANZADO.git}"
PW=$(kubectl -n plataforma get secret jenkins-admin -o jsonpath='{.data.password}' | base64 -d)
TMP=$(mktemp -d)
kubectl -n plataforma port-forward svc/jenkins 18080:8080 >/dev/null & PF=$!
trap 'kill $PF 2>/dev/null || true; rm -rf "$TMP"' EXIT
sleep 4
CRUMB=$(curl -fs -c "$TMP/cj" -u "admin:$PW" "$J/crumbIssuer/api/json" | sed -E 's/.*"crumb":"([^"]+)".*"crumbRequestField":"([^"]+)".*/\2: \1/')
H=(-s -b "$TMP/cj" -u "admin:$PW" -H "$CRUMB")
cat > "$TMP/job.xml" <<XML
<?xml version='1.1' encoding='UTF-8'?>
<flow-definition plugin="workflow-job">
  <description>Fase 3: prueba, publica en Artifact Registry con tag por commit y despliega con Helm en GCP.</description>
  <definition class="org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition" plugin="workflow-cps">
    <scm class="hudson.plugins.git.GitSCM" plugin="git">
      <configVersion>2</configVersion>
      <userRemoteConfigs><hudson.plugins.git.UserRemoteConfig><url>$REPO</url></hudson.plugins.git.UserRemoteConfig></userRemoteConfigs>
      <branches><hudson.plugins.git.BranchSpec><name>*/$BRANCH</name></hudson.plugins.git.BranchSpec></branches>
      <extensions/>
    </scm>
    <scriptPath>Proyecto/fase3/Jenkinsfile</scriptPath>
    <lightweight>true</lightweight>
  </definition>
</flow-definition>
XML
if curl -f "${H[@]}" "$J/job/$JOB/api/json" >/dev/null 2>&1; then URL="$J/job/$JOB/config.xml"; else URL="$J/createItem?name=$JOB"; fi
curl "${H[@]}" -H 'Content-Type: application/xml' -X POST "$URL" --data-binary @"$TMP/job.xml" -o /dev/null -w "job $JOB (rama $BRANCH): http %{http_code}\n"
[ -z "${CONSTRUIR:-}" ] || curl "${H[@]}" -X POST "$J/job/$JOB/build" -o /dev/null -w "ejecución lanzada: http %{http_code}\n"
