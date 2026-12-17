#!/usr/bin/env bash
# Evidencias del nodo. Uso: ./verificar-nodo.sh | tee evidencia-$(hostname).txt
set -u
t() { echo; echo "### $*"; eval "$*" 2>&1; }
t "hostname; date; uptime -s"
t "ip -br -4 addr; ip -br link"
t "sudo cat /sys/class/dmi/id/product_uuid"
t "cat /etc/machine-id"
t "sudo cat /etc/netplan/*.yaml"
t "grep -E 'k8scp|worker1' /etc/hosts"
t "swapon --show; free -h; grep -i swap /etc/fstab || echo 'fstab sin entradas de swap activas'"
t "cat /etc/modules-load.d/k8s.conf; lsmod | grep -E '^(overlay|br_netfilter)'"
t "cat /etc/sysctl.d/kubernetes.conf"
t "sysctl net.ipv4.ip_forward net.bridge.bridge-nf-call-iptables net.bridge.bridge-nf-call-ip6tables"
t "containerd --version; grep -n SystemdCgroup /etc/containerd/config.toml"
t "systemctl is-enabled containerd kubelet; systemctl is-active containerd kubelet"
t "kubeadm version -o short; kubelet --version; kubectl version --client; apt-mark showhold"
t "ping -c2 cp; ping -c2 worker1; ping -c2 8.8.8.8; getent hosts pkgs.k8s.io"
