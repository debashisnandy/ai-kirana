variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "prefix" {
  description = "Name prefix, e.g. galla -> galla-ingress-prod."
  type        = string
  default     = "galla"
}

variable "domain" {
  description = "Optional custom domain of production, e.g. galla-ai.in (its A records for @, m and api, and www, point at the prod IP). Empty = sslip.io hosts only."
  type        = string
  default     = ""

  validation {
    condition     = var.domain == "" || can(regex("^([a-z0-9]([a-z0-9-]*[a-z0-9])?\\.)+[a-z]{2,}$", var.domain))
    error_message = "domain: a lower-case host name without scheme, port or path, e.g. galla-ai.in."
  }
}
