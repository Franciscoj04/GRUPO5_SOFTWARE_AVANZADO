#!/usr/bin/env bash
# CASO 1: apagan una máquina virtual.   ./vm.sh romper [cp-2]  |  diagnosticar  |  corregir
set -uo pipefail; source "$(dirname "$0")/lib.sh"
case "${1:-}" in
romper)
  N="${2:-cp-2}"; Z=$(gcloud compute instances list --filter="name=$N" --format='value(zone.basename())' | tr -d '\r')
  titulo "Apagando $N"; ver gcloud compute instances stop "$N" --zone "$Z" --quiet
  nota "Discord recibe NodoCaido en 1 a 2 minutos." ;;
diagnosticar)
  titulo "1. ¿Qué VM está apagada?"; ver gcloud compute instances list --format='table(name,zone.basename(),status)'
  conectar
  titulo "2. ¿Cómo lo ve Kubernetes?"; ver kubectl get nodes
  titulo "3. ¿Qué pods quedaron afectados?"; kubectl get pods -A -o wide --no-headers | grep -vE ' Running | Completed ' | awk '{print $1,$2,$4}' || true
  titulo "4. Alertas"; prom alertas | grep Discord || echo "aún ninguna"
  nota "Explicar: 3 control-plane con etcd replicado toleran perder 1. worker-1 tiene las bases y Keycloak: sin él no hay compras." ;;
corregir)
  while gcloud compute instances list --filter='status=STOPPING' --format='value(name)' | grep -q .; do nota "Una VM todavía se está apagando; espero"; sleep 10; done
  titulo "Encendiendo lo que esté apagado"
  while read -r n z; do [ -n "$n" ] && ver gcloud compute instances start "$n" --zone "$z" --quiet; done \
    < <(gcloud compute instances list --filter='status=TERMINATED' --format='value(name,zone.basename())' | tr -d '\r')
  conectar; ver kubectl wait --for=condition=Ready nodes --all --timeout=240s
  nota "Alternativa declarativa: terraform apply (la VM apagada aparece como diferencia en terraform plan)." ;;
*) sed -n 2p "$0" ;;
esac
