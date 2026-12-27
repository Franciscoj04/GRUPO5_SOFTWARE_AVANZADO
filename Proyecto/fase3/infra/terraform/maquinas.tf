data "google_compute_image" "ubuntu" {
  family     = "ubuntu-2404-lts-amd64"
  project    = "ubuntu-os-cloud"
  depends_on = [google_project_service.apis]
}

resource "google_service_account" "nodos" {
  account_id   = "ticketera-nodos"
  display_name = "Nodos del clúster ticketera"
  depends_on   = [google_project_service.apis]
}

resource "google_compute_instance" "nodo" {
  for_each     = var.nodos
  name         = each.key
  zone         = each.value.zona
  machine_type = var.tipo_maquina
  tags         = ["k8s"]
  labels       = { rol = each.value.rol }

  # Si alguien apaga una VM a mano, terraform plan lo muestra y apply la enciende.
  desired_status            = var.encendidas ? "RUNNING" : "TERMINATED"
  allow_stopping_for_update = true

  boot_disk {
    initialize_params {
      image = data.google_compute_image.ubuntu.self_link
      size  = var.disco_gb
      type  = "pd-balanced"
    }
  }

  network_interface {
    subnetwork = google_compute_subnetwork.nodos.id
    network_ip = each.value.ip
  }

  metadata = {
    enable-oslogin         = "TRUE"
    block-project-ssh-keys = "TRUE"
  }

  # Sin llaves JSON: la identidad se obtiene del servidor de metadatos.
  service_account {
    email  = google_service_account.nodos.email
    scopes = ["cloud-platform"]
  }

  shielded_instance_config {
    enable_secure_boot = true
  }

  lifecycle {
    # Una imagen de Ubuntu más nueva no debe recrear los nodos con sus datos.
    ignore_changes = [boot_disk[0].initialize_params[0].image]
  }

  depends_on = [google_compute_router_nat.nat]
}
