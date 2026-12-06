variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Region of the pipeline, targets and artifact bucket, e.g. asia-south1."
  type        = string
}

variable "prefix" {
  description = "Pipeline name and target prefix, e.g. galla -> galla-staging, galla-prod."
  type        = string
  default     = "galla"
}

variable "cluster_id" {
  description = "GKE cluster id (projects/P/locations/R/clusters/NAME)."
  type        = string
}

variable "deploy_service_account" {
  description = "Email of the Cloud Deploy execution account."
  type        = string
}

variable "build_service_account" {
  description = "Email of the Cloud Build account that creates releases."
  type        = string
}

variable "canary_percentages" {
  description = "Production canary phases before 100 %, e.g. [25, 50]."
  type        = list(number)
  default     = [25, 50]

  validation {
    condition     = length(var.canary_percentages) > 0 && alltrue([for p in var.canary_percentages : p > 0 && p < 100])
    error_message = "canary_percentages: one or more values between 1 and 99."
  }
}
