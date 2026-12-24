#!/usr/bin/env bash
# Crea en Jenkins la credencial 'kubeconfig-sa' (token de la SA jenkins-agent, API interna del clúster).
# 'registry-creds' (usuario/token del registry) NO se puede automatizar sin secretos: ver manual, sección Jenkins.
set -euo pipefail
J="${JENKINS_URL:-http://localhost:32000}"
PW=$(kubectl -n plataforma get secret jenkins-admin -o jsonpath='{.data.password}' | base64 -d)
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT
TOK=$(kubectl -n plataforma get secret jenkins-agent-token -o jsonpath='{.data.token}' | base64 -d)
CA=$(kubectl -n plataforma get secret jenkins-agent-token -o jsonpath='{.data.ca\.crt}')
cat > "$TMP/kubeconfig" <<KC
apiVersion: v1
kind: Config
clusters: [{name: ticketera, cluster: {server: "https://kubernetes.default.svc", certificate-authority-data: $CA}}]
users: [{name: jenkins-agent, user: {token: $TOK}}]
contexts: [{name: ci, context: {cluster: ticketera, user: jenkins-agent, namespace: aplicacion}}]
current-context: ci
KC
PY=""; for c in python3 python py; do if "$c" -c 'import sys' >/dev/null 2>&1; then PY=$c; break; fi; done
CR=$(curl -fs -c "$TMP/cj" -u "admin:$PW" "$J/crumbIssuer/api/json")
F=$(echo "$CR" | "$PY" -c "import json,sys;print(json.load(sys.stdin)['crumbRequestField'])")
V=$(echo "$CR" | "$PY" -c "import json,sys;print(json.load(sys.stdin)['crumb'])")
curl -s -b "$TMP/cj" -u "admin:$PW" -H "$F: $V" -o /dev/null -X POST "$J/credentials/store/system/domain/_/createCredentials" \
  -F 'json={"": "4", "credentials": {"scope": "GLOBAL", "id": "kubeconfig-sa", "description": "kubeconfig SA jenkins-agent", "file": "file0", "fileName": "kubeconfig", "$class": "org.jenkinsci.plugins.plaincredentials.impl.FileCredentialsImpl"}}' \
  -F "file0=@$TMP/kubeconfig"
curl -s -u "admin:$PW" "$J/credentials/store/system/domain/_/api/json?tree=credentials%5Bid%5D"; echo
