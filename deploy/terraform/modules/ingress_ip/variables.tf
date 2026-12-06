variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "prefix" {
  description = "Name prefix, e.g. galla -> galla-ingress-prod."
  type        = string
  default     = "galla"
}
