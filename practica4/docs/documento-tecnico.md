# Práctica 4 · Ticketera, clúster propio — Documento técnico

Grupo 5 · Software Avanzado · Vacaciones de diciembre 2026

## Índice
1. [Introducción](#1-introducción)
2. [Topología](#2-topología)
3. [Preparación de los nodos](#3-preparación-de-los-nodos)
4. [Clúster con kubeadm](#4-clúster-con-kubeadm)
5. [Mapa de componentes](#5-mapa-de-componentes)
6. [Primer despliegue](#6-primer-despliegue)
7. [Persistencia tras reinicio](#7-persistencia-tras-reinicio)
8. [Matriz de decisiones técnicas](#8-matriz-de-decisiones-técnicas)
9. [Troubleshooting](#9-troubleshooting)
10. [Historial Git y entrega](#10-historial-git-y-entrega)
11. [Conclusiones](#11-conclusiones)

## 1. Introducción
Clúster Kubernetes 1.34 de dos nodos con kubeadm, containerd y Cilium sobre VM Ubuntu Server
24.04 en QEMU/KVM. Se documenta la plataforma, los componentes, un despliegue distribuido de
tres réplicas y la recuperación tras reinicio.

## 2. Topología
Ver [preparacion-plataforma.md](preparacion-plataforma.md) y [topologia.mmd](topologia.mmd)
(cp 172.16.10.10, worker1 172.16.10.11, red `k8s-net` 172.16.10.0/24, pods 192.168.0.0/16).

## 3. Preparación de los nodos
`scripts/instalar-nodo.sh`; detalle y evidencias en [preparacion-plataforma.md](preparacion-plataforma.md).

## 4. Clúster con kubeadm
`kubeadm-config.yaml`, `scripts/cluster/*`; detalle en [cluster-kubernetes.md](cluster-kubernetes.md)
y evidencia en [evidencias/cluster-ready.txt](evidencias/cluster-ready.txt).

## 5. Mapa de componentes
Tabla con comandos de verificación en [cluster-kubernetes.md](cluster-kubernetes.md#mapa-de-componentes).

## 6. Primer despliegue
- Manifiestos: `manifests/deployment.yaml` (nginx, 3 réplicas, `topologySpreadConstraints`) y
  `manifests/service.yaml` (NodePort 30080). Aplicación: `scripts/desplegar.sh`.
- **Taint del control plane:** `node-role.kubernetes.io/control-plane:NoSchedule` impide que el
  scheduler coloque pods sin toleración en cp. Se retira con `scripts/operacion/quitar-taint.sh`
  (`kubectl taint nodes cp node-role.kubernetes.io/control-plane-`) para que cp reciba pods.
  Con el taint puesto y la restricción de dispersión, la tercera réplica queda `Pending`.
- **Distribución:** evidencia de `kubectl get pods -o wide`: _[pegar salida: 2 pods en un nodo y 1 en el otro]_.
- **Acceso:** `scripts/operacion/probar-acceso.sh`: _[pegar salida: HTTP 200 desde 172.16.10.10:30080 y 172.16.10.11:30080]_.

## 7. Persistencia tras reinicio
Script `scripts/operacion/evidencia-reinicio.sh`. Evidencias:
- Antes: [evidencias/reinicio-antes.txt](evidencias/reinicio-antes.txt)
- Después: [evidencias/reinicio-despues.txt](evidencias/reinicio-despues.txt)

## 8. Matriz de decisiones técnicas
| Pregunta | Respuesta |
|---|---|
| ¿Por qué `k8scp` y no la IP del cp? | Los nodos y los certificados apuntan a un nombre (`k8scp:6443`) y no a una IP fija. El alias vive en `/etc/hosts` de ambos nodos y el certificado del API server lo incluye como SAN. Si cambia la IP del cp, basta actualizar `/etc/hosts`; no hay que volver a unir nodos ni cambiar los kubeconfig. También permitiría poner un balanceador o más control planes delante sin reconfigurar a los workers. |
| ¿Qué pasa con los pods del control plane si se detiene el kubelet del cp? | Los contenedores de etcd, kube-apiserver, kube-scheduler y kube-controller-manager ya iniciados siguen corriendo en containerd, porque detener el kubelet no mata contenedores. Pero son pods estáticos y es el kubelet quien los crea, vigila y reinicia: si uno falla no se levanta de nuevo, un cambio en `/etc/kubernetes/manifests` no se aplica y el nodo cp deja de reportar su estado (pasa a `NotReady`). Al iniciar el kubelet otra vez, vuelve a leer los manifiestos y recupera el control. |

## 9. Troubleshooting
Guía de los cinco escenarios en [troubleshooting.md](troubleshooting.md); ensayo del integrante 2
en [evidencias/troubleshooting-integrante2.txt](evidencias/troubleshooting-integrante2.txt).

## 10. Historial Git y entrega
Ramas `feature/practica4-plataforma`, `feature/practica4-cluster`, `feature/practica4-operacion`;
PR: _[#11, #13, # de operación]_. Tag `v1.0.0`: ya existe en el repositorio (consultar al
auxiliar antes de modificarlo).

## 11. Conclusiones
_[completar tras las pruebas]_
