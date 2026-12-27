resource "google_artifact_registry_repository" "imagenes" {
  repository_id = "ticketera"
  location      = var.region
  format        = "DOCKER"
  depends_on    = [google_project_service.apis]
}

# writer incluye lectura: los nodos descargan imágenes y los agentes de Jenkins, que corren en ellos, las publican.
resource "google_artifact_registry_repository_iam_member" "nodos" {
  repository = google_artifact_registry_repository.imagenes.name
  location   = var.region
  role       = "roles/artifactregistry.writer"
  member     = "serviceAccount:${google_service_account.nodos.email}"
}

resource "google_project_iam_member" "equipo" {
  for_each = {
    for p in setproduct(var.equipo, ["roles/iap.tunnelResourceAccessor", "roles/compute.osAdminLogin", "roles/compute.instanceAdmin.v1"]) :
    "${p[0]}:${p[1]}" => { correo = p[0], rol = p[1] }
  }
  project = var.project_id
  role    = each.value.rol
  member  = "user:${each.value.correo}"
}

# osAdminLogin sobre VMs con cuenta de servicio exige poder actuar como ella.
resource "google_service_account_iam_member" "equipo" {
  for_each           = var.equipo
  service_account_id = google_service_account.nodos.name
  role               = "roles/iam.serviceAccountUser"
  member             = "user:${each.value}"
}
