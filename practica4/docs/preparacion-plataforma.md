# Práctica 4 — Plataforma (Integrante 1)

## Entorno
| Nodo | Sistema | IP | MAC | vCPU | RAM | Disco |
|---|---|---|---|---|---|---|
| cp | Ubuntu Server 24.04 LTS | 172.16.10.10 | 52:54:00:e4:af:07 | 2 | 4 GB | 20 GB |
| worker1 | Ubuntu Server 24.04 LTS | 172.16.10.11 | 52:54:00:22:9e:98 | 2 | 2 GB | 20 GB |

Red virtual NAT `k8s-net` (172.16.10.0/24). Se eligió para no solaparse con la red de pods
(192.168.0.0/16), los Services (10.96.0.0/12) ni el rango por defecto de Cilium (10.0.0.0/8).

## Topología
```mermaid
flowchart TB
  internet((Internet)) --- host
  subgraph host["Anfitrión Linux · QEMU/KVM + libvirt"]
    gw["Red NAT k8s-net 172.16.10.0/24<br/>Gateway y DNS 172.16.10.1 (virbr10)"]
    subgraph cp["cp · 172.16.10.10 · 2 vCPU · 4 GB · 20 GB"]
      cps["systemd: kubelet, containerd<br/>Pods estáticos: etcd, kube-apiserver,<br/>kube-scheduler, kube-controller-manager<br/>DaemonSet: Cilium"]
    end
    subgraph w1["worker1 · 172.16.10.11 · 2 vCPU · 2 GB · 20 GB"]
      w1s["systemd: kubelet, containerd<br/>DaemonSet: Cilium"]
    end
    gw --- cp
    gw --- w1
  end
```

## Preparación
1. `./recrear-vm.sh cp` y `./recrear-vm.sh worker1` en la laptop (Ubuntu Server 24.04, 20 GB, IP fija).
2. `sudo ./instalar-nodo.sh <cp|worker1> 172.16.10.10 172.16.10.11` en cada VM.

| Configuración | Archivo | Motivo |
|---|---|---|
| Swap desactivado | /etc/fstab | El kubelet no arranca con swap activo en su configuración por defecto |
| overlay, br_netfilter | /etc/modules-load.d/k8s.conf | Capas de contenedores y filtrado del tráfico que cruza bridges |
| ip_forward, bridge-nf-call | /etc/sysctl.d/kubernetes.conf | Permitir el reenvío y filtrado de tráfico de pods |
| SystemdCgroup = true | /etc/containerd/config.toml | containerd y kubelet usan systemd como administrador de cgroups |
| Paquetes retenidos | apt-mark hold | Evitar actualizaciones de versión no planificadas |

## Evidencias
- [x] Identidad única y conectividad: salida de `verificar-nodo.sh` en ambos nodos
- [x] Versiones y paquetes retenidos
- [x] Persistencia antes del reinicio
- [x] Persistencia después del reinicio
