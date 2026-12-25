resource "google_project_service" "apis" {
  for_each = toset([
    "artifactregistry.googleapis.com",
    "billingbudgets.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "compute.googleapis.com",
    "iam.googleapis.com",
    "iap.googleapis.com",
  ])
  service            = each.value
  disable_on_destroy = false
}

resource "google_compute_network" "vpc" {
  name                    = "ticketera"
  auto_create_subnetworks = false
  depends_on              = [google_project_service.apis]
}

resource "google_compute_subnetwork" "nodos" {
  name                     = "ticketera-nodos"
  network                  = google_compute_network.vpc.id
  region                   = var.region
  ip_cidr_range            = "10.10.0.0/24"
  private_ip_google_access = true
}

# Las VMs no tienen IP pública: salen a internet por Cloud NAT.
resource "google_compute_router" "router" {
  name    = "ticketera"
  network = google_compute_network.vpc.id
  region  = var.region
}

resource "google_compute_router_nat" "nat" {
  name                               = "ticketera"
  router                             = google_compute_router.router.name
  region                             = var.region
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}

# ---------- Firewall: todo lo que no aparece aquí queda denegado ----------

resource "google_compute_firewall" "web" {
  name          = "ticketera-web"
  description   = "HTTP (redirección y reto ACME) y HTTPS públicos; incluye los health checks"
  network       = google_compute_network.vpc.id
  source_ranges = ["0.0.0.0/0"]
  target_tags   = ["k8s"]
  allow {
    protocol = "tcp"
    ports    = ["80", "443"]
  }
}

resource "google_compute_firewall" "iap" {
  name          = "ticketera-iap"
  description   = "SSH y API de Kubernetes solo por Identity-Aware Proxy"
  network       = google_compute_network.vpc.id
  source_ranges = ["35.235.240.0/20"]
  target_tags   = ["k8s"]
  allow {
    protocol = "tcp"
    ports    = ["22", "6443"]
  }
}

resource "google_compute_firewall" "interno" {
  name        = "ticketera-interno"
  description = "Tráfico entre nodos: etcd, kubelet, API y red de pods"
  network     = google_compute_network.vpc.id
  source_tags = ["k8s"]
  target_tags = ["k8s"]
  allow { protocol = "all" }
}

# ---------- Entrada pública: IP estática y balanceador TCP ----------

resource "google_compute_address" "publica" {
  name       = "ticketera-publica"
  region     = var.region
  depends_on = [google_project_service.apis]
  # El dominio (registro A) y el certificado dependen de esta IP.
  lifecycle { prevent_destroy = true }
}

resource "google_compute_region_health_check" "borde" {
  name                = "ticketera-borde"
  region              = var.region
  check_interval_sec  = 5
  timeout_sec         = 3
  healthy_threshold   = 2
  unhealthy_threshold = 2
  tcp_health_check { port = 80 }
  depends_on = [google_project_service.apis]
}

resource "google_compute_instance_group" "nodos" {
  for_each  = toset([for n in values(var.nodos) : n.zona])
  name      = "ticketera-${each.key}"
  zone      = each.key
  network   = google_compute_network.vpc.id
  instances = [for k, n in var.nodos : google_compute_instance.nodo[k].self_link if n.zona == each.key]
}

resource "google_compute_region_backend_service" "borde" {
  name                  = "ticketera-borde"
  region                = var.region
  protocol              = "TCP"
  load_balancing_scheme = "EXTERNAL"
  health_checks         = [google_compute_region_health_check.borde.id]
  dynamic "backend" {
    for_each = google_compute_instance_group.nodos
    content {
      group          = backend.value.self_link
      balancing_mode = "CONNECTION"
    }
  }
}

resource "google_compute_forwarding_rule" "borde" {
  name                  = "ticketera-borde"
  region                = var.region
  ip_address            = google_compute_address.publica.address
  ip_protocol           = "TCP"
  ports                 = ["80", "443"]
  load_balancing_scheme = "EXTERNAL"
  backend_service       = google_compute_region_backend_service.borde.id
}
