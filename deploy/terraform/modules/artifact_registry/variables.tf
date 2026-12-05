variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Repository region, e.g. asia-south1 (ADR-002: Mumbai)."
  type        = string
}

variable "repository_id" {
  description = "Repository id, e.g. galla."
  type        = string
  default     = "galla"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{0,62}$", var.repository_id))
    error_message = "repository_id: lower-case letters, digits and hyphens, starting with a letter."
  }
}

variable "writer_email" {
  description = "Service account allowed to push images (the Cloud Build account), e.g. galla-build@P.iam.gserviceaccount.com."
  type        = string
}

variable "keep_versions" {
  description = "Newest image versions kept per image, e.g. 10."
  type        = number
  default     = 10

  validation {
    condition     = var.keep_versions >= 1 && floor(var.keep_versions) == var.keep_versions
    error_message = "keep_versions: a whole number, at least 1."
  }
}

variable "source_bucket_name" {
  description = "Bucket for uploaded build sources, e.g. galla-demo-123-galla-build. Empty: <project_id>-galla-build."
  type        = string
  default     = ""

  validation {
    condition     = var.source_bucket_name == "" || (can(regex("^[a-z0-9][a-z0-9_-]{1,61}[a-z0-9]$", var.source_bucket_name)) && !startswith(var.source_bucket_name, "goog") && !strcontains(var.source_bucket_name, "google"))
    error_message = "source_bucket_name: 3-63 lower-case letters, digits, '-' or '_', not starting with 'goog' and not containing 'google'."
  }
}
