#!/usr/bin/env bash
# Recrea cp o worker1 con disco de 20 GB, Ubuntu Server 24.04 e IP fija. En la laptop, SIN sudo.
# Uso: ./recrear-vm.sh cp      o     ./recrear-vm.sh worker1
# El disco anterior NO se borra.
set -euo pipefail

NODO="${1:-}"
case "$NODO" in
  cp)      IP=172.16.10.10; MAC=52:54:00:e4:af:07; RAM=4096 ;;
  worker1) IP=172.16.10.11; MAC=52:54:00:22:9e:98; RAM=2048 ;;
  *) echo "Uso: $0 <cp|worker1>"; exit 1 ;;
esac
[[ $EUID -ne 0 ]] || { echo "Ejecútalo SIN sudo"; exit 1; }

USUARIO="${USUARIO:-javier}"
NET=k8s-net
GW=172.16.10.1
DIR=/var/lib/libvirt/images/p4
BASE="$DIR/noble-base.img"
DISCO="$DIR/$NODO.qcow2"
URL=https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img
V="sudo virsh -c qemu:///system"

sudo test ! -e "$DISCO" || { echo "Ya existe $DISCO; no lo sobrescribo"; exit 1; }
$V net-info "$NET" >/dev/null

KEY="$HOME/.ssh/id_ed25519"
[[ -f "$KEY.pub" ]] || ssh-keygen -t ed25519 -N "" -f "$KEY"
read -rsp "Contraseña nueva para $USUARIO en la VM: " PASS; echo
HASH=$(printf '%s' "$PASS" | openssl passwd -6 -stdin)

# 1) Descargar la imagen ANTES de tocar la VM actual
sudo mkdir -p "$DIR"
if ! sudo test -f "$BASE"; then
  sudo curl -fL -o "$BASE.part" "$URL"
  sudo mv "$BASE.part" "$BASE"
fi

# 2) Preparar la configuración inicial
tmp=$(mktemp -d)
cat > "$tmp/user-data" <<CLOUD
#cloud-config
hostname: $NODO
manage_etc_hosts: false
users:
  - name: $USUARIO
    groups: [sudo]
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    lock_passwd: false
    passwd: '$HASH'
    ssh_authorized_keys:
      - $(cat "$KEY.pub")
ssh_pwauth: false
CLOUD
printf 'instance-id: %s-%s\nlocal-hostname: %s\n' "$NODO" "$(date +%s)" "$NODO" > "$tmp/meta-data"
cat > "$tmp/network-config" <<NETCFG
version: 2
ethernets:
  lan:
    match: {macaddress: "$MAC"}
    dhcp4: false
    addresses: [$IP/24]
    routes: [{to: default, via: $GW}]
    nameservers: {addresses: [$GW]}
NETCFG
cloud-localds -N "$tmp/network-config" "$tmp/seed.img" "$tmp/user-data" "$tmp/meta-data"
sudo cp "$tmp/seed.img" "$DIR/$NODO-seed.img"
sudo qemu-img create -f qcow2 -b "$BASE" -F qcow2 "$DISCO" 20G

# 3) Quitar la definición anterior (se guarda una copia; el disco queda intacto)
if $V dominfo "$NODO" >/dev/null 2>&1; then
  $V dumpxml "$NODO" > "$HOME/$NODO-anterior.xml"
  $V destroy "$NODO" >/dev/null 2>&1 || true
  $V undefine "$NODO" --nvram --snapshots-metadata
fi

# 4) Crear la VM nueva
sudo virt-install --connect qemu:///system --name "$NODO" \
  --vcpus 2 --memory "$RAM" --cpu host-passthrough --osinfo ubuntu24.04 --import \
  --disk "path=$DISCO,bus=virtio" \
  --disk "path=$DIR/$NODO-seed.img,device=cdrom" \
  --network "network=$NET,model=virtio,mac=$MAC" \
  --graphics none --noautoconsole
$V autostart "$NODO"
rm -rf "$tmp"

ssh-keygen -R "$IP" >/dev/null 2>&1 || true
echo "Esperando SSH en $IP ..."
for i in $(seq 1 60); do
  ssh -o StrictHostKeyChecking=accept-new -o ConnectTimeout=3 -o BatchMode=yes "$USUARIO@$IP" true 2>/dev/null && break
  [[ $i -lt 60 ]] || { echo "Sin respuesta. Revisa: sudo virsh console $NODO"; exit 1; }
  sleep 5
done
ssh "$USUARIO@$IP" 'cloud-init status --wait >/dev/null || true; hostname; lsblk -d -o NAME,SIZE | grep vda'
echo "$NODO listo."
