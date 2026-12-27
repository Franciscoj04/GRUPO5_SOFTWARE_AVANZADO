output "ip_publica" {
  description = "IP para el registro A del dominio"
  value       = google_compute_address.publica.address
}

output "host_sslip" {
  value = "${replace(google_compute_address.publica.address, ".", "-")}.sslip.io"
}

output "registro" {
  value = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.imagenes.repository_id}"
}

output "nodos" {
  description = "Datos para el inventario de Ansible"
  value       = var.nodos
}

output "ssh" {
  value = { for k, n in var.nodos : k => "gcloud compute ssh ${k} --zone ${n.zona} --tunnel-through-iap" }
}
