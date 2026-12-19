#!/usr/bin/env bash
# Crea en Jenkins: credencial 'registry-creds' (para el registry interno basta un par ficticio) y el job Pipeline
# 'ticketera-fase2' (Pipeline from SCM -> Proyecto/fase2/Jenkinsfile). Rama configurable: BRANCH=develop
set -euo pipefail
J="${JENKINS_URL:-http://localhost:32000}"; BRANCH="${BRANCH:-develop}"
REPO="${REPO_URL:-https://github.com/Franciscoj04/GRUPO5_SOFTWARE_AVANZADO.git}"
PW=$(kubectl -n plataforma get secret jenkins-admin -o jsonpath='{.data.password}' | base64 -d)
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT
PY=""; for c in python3 python py; do if "$c" -c 'import sys' >/dev/null 2>&1; then PY=$c; break; fi; done
CR=$(curl -fs -c "$TMP/cj" -u "admin:$PW" "$J/crumbIssuer/api/json")
F=$(echo "$CR" | "$PY" -c "import json,sys;print(json.load(sys.stdin)['crumbRequestField'])"); V=$(echo "$CR" | "$PY" -c "import json,sys;print(json.load(sys.stdin)['crumb'])")
H=(-b "$TMP/cj" -u "admin:$PW" -H "$F: $V")
if ! curl -fs "${H[@]}" "$J/credentials/store/system/domain/_/credential/registry-creds/api/json" >/dev/null 2>&1; then
  curl -s "${H[@]}" -o /dev/null -X POST "$J/credentials/store/system/domain/_/createCredentials" --data-urlencode \
   'json={"": "0","credentials":{"scope":"GLOBAL","id":"registry-creds","username":"ci","password":"ci","description":"registry (interno: valores ficticios; Docker Hub: usar usuario/token reales)","$class":"com.cloudbees.plugins.credentials.impl.UsernamePasswordCredentialsImpl"}}'
fi
cat > "$TMP/job.xml" <<XML
<?xml version='1.1' encoding='UTF-8'?>
<flow-definition plugin="workflow-job">
  <description>Pipeline Fase 2: compila, prueba, construye (Kaniko), publica con tag por commit y despliega con Helm.</description>
  <definition class="org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition" plugin="workflow-cps">
    <scm class="hudson.plugins.git.GitSCM" plugin="git">
      <configVersion>2</configVersion>
      <userRemoteConfigs><hudson.plugins.git.UserRemoteConfig><url>$REPO</url></hudson.plugins.git.UserRemoteConfig></userRemoteConfigs>
      <branches><hudson.plugins.git.BranchSpec><name>*/$BRANCH</name></hudson.plugins.git.BranchSpec></branches>
      <extensions/>
    </scm>
    <scriptPath>Proyecto/fase2/Jenkinsfile</scriptPath>
    <lightweight>false</lightweight>
  </definition>
</flow-definition>
XML
if curl -fs "${H[@]}" "$J/job/ticketera-fase2/api/json" >/dev/null 2>&1; then
  curl -s "${H[@]}" -H 'Content-Type: application/xml' -X POST "$J/job/ticketera-fase2/config.xml" --data-binary @"$TMP/job.xml" -o /dev/null -w "job actualizado http %{http_code}\n"
else
  curl -s "${H[@]}" -H 'Content-Type: application/xml' -X POST "$J/createItem?name=ticketera-fase2" --data-binary @"$TMP/job.xml" -o /dev/null -w "job creado http %{http_code}\n"
fi
echo "Job: $J/job/ticketera-fase2/  (rama $BRANCH). Parámetros al construir: REGISTRY=registry.plataforma.svc.cluster.local:5000  REGISTRY_INSECURE=true"
