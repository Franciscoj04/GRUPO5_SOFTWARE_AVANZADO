data "google_project" "actual" {}

# Avisa por correo a los administradores de facturación. No detiene el gasto.
resource "google_billing_budget" "fase3" {
  billing_account = var.billing_account
  display_name    = "Ticketera Fase 3"

  budget_filter {
    projects = ["projects/${data.google_project.actual.number}"]
    # Mide el consumo bruto; de lo contrario los créditos lo dejarían siempre en 0.
    credit_types_treatment = "EXCLUDE_ALL_CREDITS"
  }

  amount {
    specified_amount { units = tostring(var.presupuesto) }
  }

  dynamic "threshold_rules" {
    for_each = [0.25, 0.5, 0.75, 0.9, 1.0]
    content { threshold_percent = threshold_rules.value }
  }

  depends_on = [google_project_service.apis]
}
