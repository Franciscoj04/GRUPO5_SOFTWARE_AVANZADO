# Guía para probar el bloque de Operación (Práctica 4)

Quien tenga el clúster ejecuta esto **en cp**, con los dos nodos en `Ready`.

## Prerrequisitos
- Las dos VM encendidas y el clúster ya creado (`instalar-nodo.sh`, `init-cluster.sh`, Cilium y `kubeadm join`).
- `kubectl` configurado para el usuario normal en cp (no root): `kubectl get nodes` debe responder sin `sudo`.
- El nodo del control plane se llama `cp` (el script del taint usa ese nombre).
- Los nodos tienen internet (se descarga `nginx:1.27-alpine`).

## 0. Llevar los archivos a cp
Desde el **anfitrión**, en la raíz del repo (rama `feature/practica4-operacion` o `develop` ya integrada):
```bash
scp -r practica4 <usuario>@172.16.10.10:~/
ssh <usuario>@172.16.10.10
```
Dentro de cp, **todos los comandos siguientes se ejecutan desde `~`** (la carpeta que contiene `practica4/`):
```bash
cd ~
kubectl get nodes          # cp y worker1 Ready
chmod +x practica4/scripts/desplegar.sh practica4/scripts/operacion/*.sh
```

## 1. Despliegue, acceso y evidencia "antes"
```bash
./practica4/scripts/operacion/probar-bloque3.sh antes
```
Hace: retira el taint del cp → aplica Deployment y Service → espera 3 pods → comprueba HTTP 200 en
`172.16.10.10:30080` y `172.16.10.11:30080` → guarda `docs/evidencias/reinicio-antes.txt`.

**Debe verse:** 3 pods `Running`, repartidos 2 en un nodo y 1 en el otro, y `HTTP 200` en ambas IPs.

## 2. Reinicio (sin intervención)
Reiniciar las dos VM, nada más:
```bash
# en worker1:  sudo reboot
# en cp:       sudo reboot
```
No ejecutar `kubeadm`, `systemctl` ni `kubectl` para "ayudar": se prueba que sube solo.

## 3. Evidencia "después"
Cuando cp responda por SSH:
```bash
./practica4/scripts/operacion/probar-bloque3.sh despues
```
Espera hasta 5 min a que los nodos estén `Ready` y los 3 pods `Running`, y guarda
`docs/evidencias/reinicio-despues.txt` (incluye swap vacío, módulos cargados y acceso NodePort).

## 4. Ensayo de `drain` (escenario 5)
```bash
./practica4/scripts/operacion/probar-bloque3.sh drain
```
Muestra worker1 en `SchedulingDisabled` y algún pod `Pending` por la restricción de dispersión;
después hace `uncordon` y reparte otra vez.

## 5. Otros escenarios
Los demás (kubelet del worker, cgroups, scheduler, CoreDNS) están en `practica4/docs/troubleshooting.md`.

## 6. Traer las evidencias al anfitrión
Las evidencias se guardan dentro de cp. Desde el **anfitrión**:
```bash
scp '<usuario>@172.16.10.10:~/practica4/docs/evidencias/reinicio-*.txt' practica4/docs/evidencias/
```
Después pegar en `documento-tecnico.md` (sección 6) la salida de `kubectl get pods -o wide` y de `probar-acceso.sh`, y completar las conclusiones.

## Qué entregar a Operación
- `practica4/docs/evidencias/reinicio-antes.txt` y `reinicio-despues.txt`
- Salida del paso 1 (pods repartidos y HTTP 200) y del paso 4
- Cualquier error o cambio que hubo que hacer a los scripts

## Si algo falla
| Síntoma | Causa probable | Qué hacer |
|---|---|---|
| Un pod queda `Pending` | taint del cp sigue puesto | `./practica4/scripts/operacion/quitar-taint.sh` |
| `curl` falla en una IP | nodo `NotReady` o Cilium caído | `kubectl get nodes`; `kubectl -n kube-system get pods -o wide` |
| Nodos no vuelven a `Ready` tras reiniciar | swap activo, módulos sin cargar o kubelet sin `enable` | `swapon --show`; `lsmod \| grep br_netfilter`; `systemctl is-enabled kubelet containerd` |
