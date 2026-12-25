#!/usr/bin/env bash
# Evidencia pedida a Plataforma: kubectl get ns,nodes,svc -A y helm list -A
set -u
kubectl get ns,nodes -o wide; kubectl get svc -A; helm list -A
kubectl get pods -A -o wide | grep -E 'aplicacion|datos|plataforma|observabilidad'
kubectl get pvc -A; kubectl -n aplicacion get hpa,pdb
