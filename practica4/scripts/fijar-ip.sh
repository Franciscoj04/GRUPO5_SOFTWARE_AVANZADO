#!/usr/bin/env bash
# Deja IP fija DENTRO de una VM. Uso: sudo ./fijar-ip.sh 172.16.10.10
set -euo pipefail
IP="${1:?Uso: sudo $0 <IP>}"
GW="172.16.10.1"
[[ $EUID -eq 0 ]] || { echo "Ejecuta con sudo"; exit 1; }
systemd-detect-virt --vm --quiet || { echo "ALTO: esto no es una máquina virtual."; exit 1; }
IF=$(ip -o -4 route show default | awk '{print $5; exit}')
[[ -n "$IF" ]] || { echo "No encontré la interfaz de red"; exit 1; }

[[ -d /etc/cloud/cloud.cfg.d ]] && echo 'network: {config: disabled}' > /etc/cloud/cloud.cfg.d/99-disable-network-config.cfg
mkdir -p /root/netplan-respaldo
mv /etc/netplan/*.yaml /root/netplan-respaldo/ 2>/dev/null || true
cat > /etc/netplan/01-k8s.yaml <<NET
network:
  version: 2
  ethernets:
    $IF:
      dhcp4: false
      addresses: [$IP/24]
      routes: [{to: default, via: $GW}]
      nameservers: {addresses: [$GW]}
NET
chmod 600 /etc/netplan/01-k8s.yaml
netplan generate
systemd-run --on-active=3 netplan apply
echo "La IP cambia a $IP en 3 segundos."
