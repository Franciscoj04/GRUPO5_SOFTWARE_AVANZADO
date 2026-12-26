#!/usr/bin/env bash
# Llama sin parar al health check de un ambiente desde un pod temporal (no hace falta instalar grpcurl).
# Uso: sondear-produccion.sh [produccion|staging]     Ctrl+C para terminar.
source "$(dirname "$0")/lib.sh"
ambiente="${1:-produccion}"; ambiente_valido "$ambiente"
pod="sonda-$RANDOM"
trap 'k delete pod "$pod" -n default --now --wait=false >/dev/null 2>&1' EXIT
k run "$pod" -n default --image=fullstorydev/grpcurl:v1.9.3-alpine --restart=Never --command -- sh -c "
  while true; do for s in catalogo:50051 notificaciones:50052; do
    r=\$(grpcurl -plaintext -max-time 3 ticketera-\${s%%:*}.$ambiente.svc.cluster.local:\${s##*:} grpc.health.v1.Health/Check 2>&1 | tr -d '\n')
    echo \"\$(date +%T) $ambiente \${s%%:*} \$r\"
  done; sleep 2; done"
k wait pod/"$pod" -n default --for=condition=Ready --timeout=90s >/dev/null
k logs -f "$pod" -n default
