variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id: 6-30 lower-case letters, digits or hyphens, starting with a letter."
  }
}

variable "region" {
  description = "Region of the state bucket, e.g. asia-south1 (ADR-002)."
  type        = string
  default     = "asia-south1"

  validation {
    condition     = can(regex("^[a-z]+-[a-z]+[0-9]+$", var.region))
    error_message = "region: a Google Cloud region id such as asia-south1."
  }
}

variable "state_bucket" {
  description = "Globally unique name of the state bucket, e.g. galla-demo-123-galla-tfstate."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9_-]{1,61}[a-z0-9]$", var.state_bucket)) && !startswith(var.state_bucket, "goog") && !strcontains(var.state_bucket, "google")
    error_message = "state_bucket: 3-63 lower-case letters, digits, '-' or '_', not starting with 'goog' and not containing 'google'."
  }
}
