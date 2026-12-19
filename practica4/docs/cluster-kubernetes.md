# Práctica 4 — Clúster (Integrante 2)

## Archivos

- [`kubeadm-config.yaml`](../kubeadm-config.yaml)
- [`scripts/cluster/init-cluster.sh`](../scripts/cluster/init-cluster.sh)
- [`scripts/cluster/instalar-cilium.sh`](../scripts/cluster/instalar-cilium.sh)
- [`scripts/cluster/regenerar-join.sh`](../scripts/cluster/regenerar-join.sh)

## Inicialización en cp

Desde la raíz del repositorio en el host, copiar los archivos a `cp`:

```bash
scp -r practica4 <usuario>@172.16.10.10:~/
ssh <usuario>@172.16.10.10
```

Dentro de la VM `cp`:

```bash
cd ~/practica4
chmod +x scripts/cluster/*.sh
./scripts/cluster/init-cluster.sh
```

El archivo usa:

- control plane: `172.16.10.10`
- endpoint estable: `k8scp:6443`
- red de pods: `192.168.0.0/16`
- red de Services: `10.96.0.0/12`
- runtime: `containerd` en `/run/containerd/containerd.sock`

## Configuración de kubectl

`init-cluster.sh` copia `/etc/kubernetes/admin.conf` a
`~/.kube/config` con permisos `600`, propiedad del usuario.
No subir ese archivo ni compartirlo.

## Cilium

Después de inicializar, ejecutar en `cp`:

```bash
./scripts/cluster/instalar-cilium.sh
```

El script instala el CLI si no existe y despliega Cilium. Después de
unir `worker1`, verificar la conectividad de la red de pods:

```bash
cilium connectivity test
```

Mientras el taint `node-role.kubernetes.io/control-plane:NoSchedule`
siga activo, las pruebas pueden detectar un solo nodo con workloads
programables. Para probar tráfico entre ambos sin cambiar el taint, se
puede fijar temporalmente el servidor de prueba a `cp` y el cliente a
`worker1`, como se hizo para la evidencia.

Puede sustituirse por Helm según la guía oficial utilizada en clase.

Cilium se configura con `ipam.mode=kubernetes` para utilizar los
`PodCIDR` que kubeadm asigna a cada nodo desde `192.168.0.0/16`.
Sin esta opción, Cilium usa su pool por defecto (`10.0.0.0/8`), que no
coincide con la subred declarada en kubeadm.

La comprobación entre nodos consistió en consultar un Service HTTP
desde un pod fijado a `worker1`, servido por un pod fijado a `cp`.
Respondió `cross-node-ok`; los recursos temporales se eliminaron al
terminar. La salida está en el archivo de evidencia.

## Unión del worker

En `cp`, generar el comando actual:

```bash
./scripts/cluster/regenerar-join.sh
```

Ejecutar el comando generado únicamente en `worker1`. Luego, desde
`cp`:

```bash
kubectl get nodes -w
```

Es un secreto temporal: no copiarlo a Git ni conservarlo en
evidencias sin sanitizar.

## Matriz de decisiones

| Decisión | Motivo | Impacto |
|---|---|---|
| Usar `k8scp` como `controlPlaneEndpoint` | El alias estable está en `/etc/hosts` de ambos nodos y se incluye como nombre DNS en el certificado del API server | `advertiseAddress` sigue usando la IP real de `cp`; si cambia, actualizar `/etc/hosts`, la dirección anunciada y los certificados según corresponda |
| `advertiseAddress: 172.16.10.10` | El API server anuncia su interfaz de red real | Permite que los nodos alcancen el control plane |
| `podSubnet: 192.168.0.0/16` | El rango no coincide con la red NAT ni con los Services | Evita solapamiento con `172.16.10.0/24` |
| Detener kubelet en `cp` | Los pods estáticos dejan de ser recreados o supervisados por el nodo | Los contenedores existentes podrían seguir visibles momentáneamente, pero Kubernetes no podrá gestionarlos hasta reiniciar kubelet; el control plane puede quedar indisponible |

## Mapa de componentes

| Componente | Ubicación | Forma | Verificación |
|---|---|---|---|
| etcd | `cp` | Pod estático | `kubectl -n kube-system get pods -l component=etcd -o wide` |
| kube-apiserver | `cp` | Pod estático | `kubectl get --raw=/readyz` |
| kube-scheduler | `cp` | Pod estático | `kubectl -n kube-system get pods -o wide \| grep kube-scheduler` |
| kube-controller-manager | `cp` | Pod estático | `kubectl -n kube-system get pods -o wide \| grep kube-controller-manager` |
| kubelet | Ambos | systemd | `systemctl status kubelet --no-pager` |
| containerd | Ambos | systemd | `systemctl status containerd --no-pager` |
| Cilium | Ambos | DaemonSet | `kubectl -n kube-system get ds,pods -o wide \| grep cilium` |
| CoreDNS | Clúster | Deployment | `kubectl -n kube-system get deploy,pods -o wide \| grep coredns` |

## Comandos de verificación

```bash
kubectl get nodes -o wide
kubectl get pods -A -o wide
sudo ls -l /etc/kubernetes/manifests
kubectl -n kube-system get ds,pods -o wide
kubectl -n kube-system get deploy coredns
systemctl is-active kubelet containerd
sudo ctr -n k8s.io containers list
```

## Ensayos de troubleshooting

Se probaron y restauraron estos escenarios:

- Al mover `kube-scheduler.yaml` fuera de `/etc/kubernetes/manifests`,
  desapareció el pod estático; al devolverlo, el scheduler volvió a
  `Running`.
- CoreDNS se escaló de `2` a `0` réplicas y se restauró a `2/2`.
- Al detener el kubelet de `worker1`, el nodo pasó a `NotReady`; al
  iniciarlo de nuevo, recuperó `Ready` y Cilium quedó `2/2`.

La salida está en
[`docs/evidencias/troubleshooting-integrante2.txt`](evidencias/troubleshooting-integrante2.txt).

## Evidencia requerida

Guardar únicamente salida sanitizada:

La evidencia del estado actual se guarda en
[`docs/evidencias/cluster-ready.txt`](evidencias/cluster-ready.txt).

```bash
kubectl get nodes -o wide | tee evidencia-nodes-ready.txt
sudo ls -l /etc/kubernetes/manifests | tee evidencia-manifiestos-estaticos.txt
kubectl -n kube-system get ds,pods -o wide | tee evidencia-cilium.txt
kubectl -n kube-system get deploy,pods -o wide | grep coredns | tee evidencia-coredns.txt
systemctl status kubelet containerd --no-pager | tee evidencia-systemd.txt
```
