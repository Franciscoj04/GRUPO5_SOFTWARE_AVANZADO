#!/usr/bin/env bash
# Pasos comunes para cp y worker1 (Ubuntu Server 24.04). Se ejecuta DENTRO de cada VM.
#   En cp:      sudo ./instalar-nodo.sh cp 172.16.10.10 172.16.10.11
#   En worker1: sudo ./instalar-nodo.sh worker1 172.16.10.10 172.16.10.11
set -euo pipefail

K8S_MINOR="v1.34"
NODO="${1:-}"
CP_IP="${2:-172.16.10.10}"
W1_IP="${3:-172.16.10.11}"

[[ "$NODO" == "cp" || "$NODO" == "worker1" ]] || { echo "Uso: sudo $0 <cp|worker1> [IP_CP] [IP_WORKER]"; exit 1; }
[[ $EUID -eq 0 ]] || { echo "Ejecuta con sudo"; exit 1; }
systemd-detect-virt --vm --quiet || { echo "ALTO: esto no es una máquina virtual. No se ejecuta en la laptop."; exit 1; }
if [[ -f /etc/kubernetes/kubelet.conf && "${FORZAR:-0}" != "1" ]]; then
  echo "Este nodo ya pertenece a un clúster; no se modifica."; exit 1
fi
export DEBIAN_FRONTEND=noninteractive
paso() { echo; echo "==> $*"; }

paso "1/7 Hostname y alias k8scp en /etc/hosts"
hostnamectl set-hostname "$NODO"
sed -i -E '/^127\.0\.1\.1/d; /[[:space:]](k8scp|cp|worker1)([[:space:]]|$)/d; /# k8s-lab$/d' /etc/hosts
sed -i "1a 127.0.1.1 $NODO" /etc/hosts
cat >> /etc/hosts <<HOSTS
$CP_IP cp k8scp # k8s-lab
$W1_IP worker1 # k8s-lab
HOSTS

paso "2/7 Desactivar swap (ahora y de forma permanente)"
swapoff -a
sed -i -E '/^[[:space:]]*[^#].*[[:space:]]swap[[:space:]]/ s/^/#/' /etc/fstab

paso "3/7 Módulos del kernel"
cat > /etc/modules-load.d/k8s.conf <<MODS
overlay
br_netfilter
MODS
modprobe overlay
modprobe br_netfilter

paso "4/7 Parámetros de red (sysctl)"
cat > /etc/sysctl.d/kubernetes.conf <<SYSCTL
net.bridge.bridge-nf-call-iptables  = 1
net.bridge.bridge-nf-call-ip6tables = 1
net.ipv4.ip_forward                 = 1
SYSCTL
sysctl --system >/dev/null

paso "5/7 Paquetes base y containerd"
apt-get update
apt-get install -y apt-transport-https ca-certificates curl gpg conntrack socat containerd
mkdir -p /etc/containerd
containerd config default > /etc/containerd/config.toml
sed -i 's/SystemdCgroup = false/SystemdCgroup = true/' /etc/containerd/config.toml
grep -q 'SystemdCgroup = true' /etc/containerd/config.toml || { echo "ERROR: SystemdCgroup no quedó en true"; exit 1; }
systemctl enable containerd
systemctl restart containerd

paso "6/7 kubelet, kubeadm y kubectl $K8S_MINOR"
mkdir -p -m 755 /etc/apt/keyrings
curl -fsSL "https://pkgs.k8s.io/core:/stable:/$K8S_MINOR/deb/Release.key" \
  | gpg --dearmor --yes -o /etc/apt/keyrings/kubernetes-apt-keyring.gpg
echo "deb [signed-by=/etc/apt/keyrings/kubernetes-apt-keyring.gpg] https://pkgs.k8s.io/core:/stable:/$K8S_MINOR/deb/ /" \
  > /etc/apt/sources.list.d/kubernetes.list
apt-get update
apt-get install -y --allow-change-held-packages kubelet kubeadm kubectl
apt-mark hold kubelet kubeadm kubectl
systemctl enable kubelet

paso "7/7 Configurar crictl (diagnóstico)"
cat > /etc/crictl.yaml <<CRI
runtime-endpoint: unix:///run/containerd/containerd.sock
image-endpoint: unix:///run/containerd/containerd.sock
CRI

echo
echo "Nodo $(hostname) preparado: $(kubeadm version -o short)"
