#!/usr/bin/env bash
# Muestra las URLs, usuarios y contraseñas para la calificación (salen del clúster, no del repositorio).   ./accesos.sh
set -uo pipefail; source "$(dirname "$0")/lib.sh"; conectar; cargar_host
cat <<T
Ticketera   https://$PUBLIC_HOST            comprador1 / staff1 / admin1 : $DEMO_PASSWORD
Keycloak    https://$PUBLIC_HOST/auth/admin  admin : $(secreto $PLAT keycloak-admin KEYCLOAK_ADMIN_PASSWORD)
Grafana     https://$PUBLIC_HOST/grafana     admin : $(secreto observabilidad grafana-admin admin-password)
Jenkins     http://localhost:18080           admin : $(secreto $PLAT jenkins-admin password)
            (abrir antes: kubectl -n plataforma port-forward svc/jenkins 18080:8080)
MLflow      http://localhost:5000            (kubectl -n aplicacion port-forward svc/mlflow 5000:5000)
T
