# Guía de troubleshooting en vivo (Práctica 4)

Para cada escenario: qué se ve, qué significa, cómo se corrige y por qué.
Todos los comandos de `kubectl` se ejecutan en `cp`; los de `systemctl`, en el nodo indicado.

## 1. Kubelet del worker detenido

- **Cómo lo provocan:** `sudo systemctl stop kubelet` en worker1.
- **Síntoma:** tras ~40 s `kubectl get nodes` muestra worker1 `NotReady`.
- **Qué ocurre:** el kubelet es quien reporta el estado del nodo (heartbeat/Lease). Sin él, el
  control plane marca el nodo como `Unknown`. Los contenedores que ya corrían siguen vivos en
  containerd, pero nadie los supervisa. Pasado el tiempo de tolerancia (~5 min) el controller
  expulsa los pods y se recrean en otro nodo.
- **Diagnóstico:** `kubectl describe node worker1` (Conditions, Lease); en worker1
  `systemctl status kubelet` y `journalctl -u kubelet -n 50 --no-pager`.
- **Corrección:** `sudo systemctl start kubelet`; verificar con `kubectl get nodes -w`.
- **Persistencia:** `systemctl is-enabled kubelet` debe decir `enabled`.

## 2. Cgroups de containerd alterados

- **Cómo lo provocan:** cambian `SystemdCgroup = true` a `false` en `/etc/containerd/config.toml`
  y reinician containerd.
- **Síntoma:** pods nuevos o reiniciados en ese nodo quedan en `ContainerCreating` o
  `CrashLoopBackOff`; el kubelet registra errores de cgroup.
- **Qué ocurre:** kubelet usa el driver `systemd` y containerd pasó a `cgroupfs`; los dos
  administradores de cgroups discrepan y los sandboxes no arrancan de forma estable.
- **Diagnóstico:** `grep SystemdCgroup /etc/containerd/config.toml`;
  `journalctl -u kubelet -n 50 --no-pager`; `kubectl describe pod <pod>` (Events).
- **Corrección:**
  ```bash
  sudo sed -i 's/SystemdCgroup = false/SystemdCgroup = true/' /etc/containerd/config.toml
  sudo systemctl restart containerd
  sudo systemctl restart kubelet
  ```
- **Verificación:** `grep SystemdCgroup /etc/containerd/config.toml` y pods en `Running`.

## 3. Manifiesto del scheduler movido

- **Cómo lo provocan:** `sudo mv /etc/kubernetes/manifests/kube-scheduler.yaml /tmp/`.
- **Síntoma:** el pod `kube-scheduler-cp` desaparece. Lo ya programado sigue funcionando, pero
  los pods nuevos (por ejemplo, tras `kubectl scale`) se quedan en `Pending` sin evento de
  asignación.
- **Qué ocurre:** el kubelet vigila `/etc/kubernetes/manifests` y elimina el pod estático cuando
  el archivo sale. Sin scheduler nadie asigna nodo a los pods nuevos.
- **Diagnóstico:** `sudo ls /etc/kubernetes/manifests`; `kubectl -n kube-system get pods`;
  `kubectl describe pod <pendiente>` (sin eventos `Scheduled`).
- **Corrección:** `sudo mv /tmp/kube-scheduler.yaml /etc/kubernetes/manifests/`; esperar
  `kubectl -n kube-system get pods -w` hasta `Running`.

## 4. CoreDNS escalado a cero

- **Cómo lo provocan:** `kubectl -n kube-system scale deploy coredns --replicas=0`.
- **Síntoma:** los pods ya no resuelven nombres de Service (`nslookup kubernetes.default` falla);
  la comunicación por IP sigue funcionando.
- **Qué ocurre:** CoreDNS es el DNS del clúster, un Deployment normal; con 0 réplicas no hay
  quien responda en `10.96.0.10`.
- **Diagnóstico:** `kubectl -n kube-system get deploy coredns`;
  `kubectl run dns --rm -it --image=busybox:1.36 --restart=Never -- nslookup kubernetes.default`.
- **Corrección:** `kubectl -n kube-system scale deploy coredns --replicas=2` y
  `kubectl -n kube-system rollout status deploy coredns`.

## 5. Nodo vaciado con `kubectl drain`

- **Cómo lo provocan:** `kubectl drain worker1 --ignore-daemonsets --delete-emptydir-data`.
- **Síntoma:** worker1 pasa a `Ready,SchedulingDisabled`; los pods de `ticketera-web` se
  expulsan y se recrean. Por la restricción de dispersión (`DoNotSchedule`) los que no caben en
  cp quedan en `Pending` (con un solo nodo disponible el skew máximo se rompe).
- **Qué ocurre:** `drain` hace `cordon` (marca no programable) y desaloja pods; los DaemonSets
  (Cilium, kube-proxy) se quedan.
- **Diagnóstico:** `kubectl get nodes`; `kubectl get pods -o wide`;
  `kubectl describe pod <pendiente>` (mensaje de `topology spread constraints`).
- **Corrección:** `kubectl uncordon worker1`. Los pods `Pending` se programan solos; para
  rebalancear, `kubectl rollout restart deployment/ticketera-web`.

## Checklist rápida ante cualquier falla

1. `kubectl get nodes` ¿alguno `NotReady` o `SchedulingDisabled`?
2. `kubectl get pods -A -o wide` ¿qué está `Pending`/`Error` y en qué nodo?
3. `kubectl describe pod/node <nombre>`: Events y Conditions.
4. En el nodo: `systemctl status kubelet containerd`, `journalctl -u kubelet -n 50 --no-pager`.
5. `sudo ls /etc/kubernetes/manifests` (control plane) y `sudo crictl ps -a`.
