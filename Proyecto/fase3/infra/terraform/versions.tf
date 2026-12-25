terraform {
  required_version = ">= 1.9"
  required_providers {
    google = { source = "hashicorp/google", version = "~> 7.0" }
  }
  # Configuración parcial: terraform init -backend-config="bucket=PROYECTO-tfstate"
  backend "gcs" { prefix = "fase3" }
}

provider "google" {
  project = var.project_id
  region  = var.region
  # La API de presupuestos exige indicar el proyecto que consume la cuota.
  user_project_override = true
  billing_project       = var.project_id
}
