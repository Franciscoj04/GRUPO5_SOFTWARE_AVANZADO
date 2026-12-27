# Despliegue en Google Cloud

Diagrama: [gcp-infraestructura.mmd](diagrams/gcp-infraestructura.mmd). Todo se crea con Terraform y Ansible; nada a mano en la consola.

Requisitos en Windows: gcloud, Terraform, kubectl, Helm, Docker Desktop y Git Bash.

## 1. Infraestructura (Terraform)

```bash
gcloud auth login && gcloud auth application-default login
cd infra/terraform
terraform -chdir=bootstrap init && terraform -chdir=bootstrap apply -var project_id=PROYECTO   # solo la primera vez
cp terraform.tfvars.example terraform.tfvars                                                    # completar
terraform init -backend-config="bucket=PROYECTO-tfstate"
terraform apply
terraform output ip_publica        # IP para el registro A del dominio
```

## 2. Clúster (Ansible, en un contenedor)

```powershell
cd infra\ansible; .\ejecutar.ps1
```

Instala containerd, kubeadm y kubelet, y un clúster con 3 control-plane (etcd replicado) y 1 worker. Se puede repetir.

## 3. Plataforma, observabilidad y aplicaciones (Git Bash, desde `Proyecto/fase3`)

```bash
./scripts/gcp/tunel.sh                                   # terminal aparte
export KUBECONFIG=~/.kube/ticketera-gcp PUBLIC_HOST=34-41-161-200.sslip.io
export REGISTRY=us-central1-docker.pkg.dev/ticketera-g5-1996/ticketera TAG=v3.0.0
./scripts/gcp/desplegar-base.sh
DISCORD_WEBHOOK_URL='...' ./scripts/k8s/08-observabilidad.sh
./scripts/gcp/imagenes.sh                                # solo el primer despliegue; después publica Jenkins
ISSUER=letsencrypt-staging ./scripts/gcp/desplegar-apps.sh
./scripts/k8s/15-integrante2.sh                          # repite con el certificado de producción
```

## 4. Jenkins

```bash
BRANCH=develop CONSTRUIR=1 ./scripts/k8s/14-jenkins-job.sh
kubectl -n plataforma port-forward svc/jenkins 18080:8080     # http://localhost:18080
```

Kaniko publica con la identidad de la VM y Helm con la ServiceAccount del agente: no hay credenciales guardadas.

## Contraseñas (viven solo en Secrets del clúster)

```bash
kubectl -n plataforma     get secret keycloak-admin -o jsonpath='{.data.DEMO_PASSWORD}' | base64 -d            # comprador1, staff1, admin1
kubectl -n plataforma     get secret keycloak-admin -o jsonpath='{.data.KEYCLOAK_ADMIN_PASSWORD}' | base64 -d  # consola de Keycloak
kubectl -n observabilidad get secret grafana-admin  -o jsonpath='{.data.admin-password}' | base64 -d
kubectl -n plataforma     get secret jenkins-admin  -o jsonpath='{.data.password}' | base64 -d
```

## Costos: apagar y encender

```bash
cd infra/terraform
terraform apply -var encendidas=false      # al terminar la sesión
terraform apply                            # enciende; el clúster vuelve solo en unos 5 minutos
```

Con las VMs apagadas siguen costando los discos, la IP y el balanceador. El presupuesto avisa por correo al 25, 50, 75, 90 y 100 %.
