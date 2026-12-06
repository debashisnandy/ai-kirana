variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id: 6-30 lower-case letters, digits or hyphens, starting with a letter."
  }
}

variable "region" {
  description = "Region of the cluster, e.g. asia-south1."
  type        = string
  default     = "asia-south1"
}

variable "cluster_name" {
  description = "GKE cluster name (envs/demo output gke_cluster), e.g. galla."
  type        = string
  default     = "galla"
}

variable "keda_account_id" {
  description = "Account id of KEDA's Google service account (modules/gke_iam), e.g. galla-keda."
  type        = string
  default     = "galla-keda"
}

variable "keda_chart_version" {
  description = "KEDA Helm chart version, pinned, e.g. 2.21.1."
  type        = string
  default     = "2.21.1"

  validation {
    condition     = can(regex("^[0-9]+\\.[0-9]+\\.[0-9]+$", var.keda_chart_version))
    error_message = "keda_chart_version: an exact version such as 2.21.1 (no ranges)."
  }
}
