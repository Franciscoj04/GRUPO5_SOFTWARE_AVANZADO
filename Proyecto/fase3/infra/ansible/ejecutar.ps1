# Ejecuta Ansible dentro de un contenedor con tu sesiÃ³n de gcloud.
#   .\ejecutar.ps1                              instala el clÃºster completo
#   .\ejecutar.ps1 ansible all -m ping          cualquier otro comando
param([Parameter(ValueFromRemainingArguments)][string[]]$Comando = @("ansible-playbook", "sitio.yml"))
$proyecto = gcloud config list --format="value(core.project)"
docker build -q -t ticketera-ansible $PSScriptRoot
if ($LASTEXITCODE) { exit $LASTEXITCODE }
docker run --rm -e "PROJECT_ID=$proyecto" `
  -v "${env:APPDATA}\gcloud:/gcloud-host:ro" -v "${PSScriptRoot}:/ansible" -v "ticketera-llaves:/llaves" `
  ticketera-ansible @Comando
exit $LASTEXITCODE
