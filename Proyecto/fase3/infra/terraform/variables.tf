variable "project_id" {
  description = "Proyecto de Google Cloud con la prueba gratuita activa"
  type        = string
}

variable "billing_account" {
  description = "ID de la cuenta de facturación (XXXXXX-XXXXXX-XXXXXX)"
  type        = string
}

variable "region" {
  type    = string
  default = "us-central1"
}

variable "nodos" {
  description = "Máquinas del clúster. Los 3 control-plane también ejecutan cargas."
  type = map(object({
    rol  = string
    zona = string
    ip   = string
  }))
  default = {
    cp-1     = { rol = "control-plane", zona = "us-central1-a", ip = "10.10.0.11" }
    cp-2     = { rol = "control-plane", zona = "us-central1-b", ip = "10.10.0.12" }
    cp-3     = { rol = "control-plane", zona = "us-central1-c", ip = "10.10.0.13" }
    worker-1 = { rol = "worker", zona = "us-central1-a", ip = "10.10.0.21" }
  }
  validation {
    condition     = alltrue([for n in values(var.nodos) : contains(["control-plane", "worker"], n.rol)])
    error_message = "El rol debe ser control-plane o worker."
  }
}

variable "tipo_maquina" {
  type    = string
  default = "e2-standard-2"
}

variable "disco_gb" {
  type    = number
  default = 50
}

variable "encendidas" {
  description = "false apaga todas las VMs (ahorro de créditos); true las enciende"
  type        = bool
  default     = true
}

variable "presupuesto" {
  description = "Monto del presupuesto, en la moneda de la cuenta de facturación"
  type        = number
  default     = 100
}

variable "equipo" {
  description = "Correos con acceso SSH y al API de Kubernetes por IAP"
  type        = set(string)
  default     = []
}
