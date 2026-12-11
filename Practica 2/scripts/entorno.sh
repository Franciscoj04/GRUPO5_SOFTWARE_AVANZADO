#!/usr/bin/env bash
# Registra hardware y versiones usadas en la corrida (para la metodologia).
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
echo "fecha: $(date -Is)"
echo "so: $(uname -srm)"
if command -v powershell.exe >/dev/null 2>&1; then
  powershell.exe -NoProfile -Command "\$c=Get-CimInstance Win32_Processor|Select -First 1; \"cpu: \$(\$c.Name.Trim()) (\$(\$c.NumberOfCores) nucleos, \$(\$c.NumberOfLogicalProcessors) hilos)\"; \"ram_gb: \$([math]::Round((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory/1GB,1))\"" | tr -d '\r'
else
  echo "cpu: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2 | xargs) ($(nproc) hilos)"
  echo "ram_gb: $(awk '/MemTotal/{printf "%.1f", $2/1048576}' /proc/meminfo)"
fi
echo "docker: $(docker version --format '{{.Server.Version}}')"
echo "docker_compose: $(docker compose version --short)"
echo "docker_recursos: $(docker info --format '{{.NCPU}} CPU, {{.MemTotal}} bytes')"
echo "ghz: $(ghz --version 2>&1 | head -1)"
echo "k6: $(k6 version | head -1)"
for l in "${LANGS[@]}"; do echo "imagen_$l: ${IMAGES[$l]} ($(docker image inspect "${IMAGES[$l]}" --format '{{.Id}}' 2>/dev/null | cut -c1-19))"; done
echo "limites_contenedor: 1 vCPU, 512 MB (docker-compose.yml)"
echo "commit: $(git -C "$(winpath "$ROOT_DIR")" rev-parse --short HEAD 2>/dev/null)"
