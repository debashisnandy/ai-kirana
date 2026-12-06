variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Bucket location, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "bucket_name" {
  description = "Globally unique bucket name, e.g. galla-demo-123-galla-data."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9_-]{1,61}[a-z0-9]$", var.bucket_name)) && !startswith(var.bucket_name, "goog") && !strcontains(var.bucket_name, "google")
    error_message = "bucket_name: 3-63 lower-case letters, digits, '-' or '_', starting and ending with a letter or digit, not starting with 'goog' and not containing 'google'."
  }
}

variable "audio_retention_days" {
  description = "Days after which uploaded audio (audio/ prefix) is deleted, e.g. 30."
  type        = number
  default     = 30

  validation {
    condition     = var.audio_retention_days >= 1 && floor(var.audio_retention_days) == var.audio_retention_days
    error_message = "audio_retention_days: a whole number of days, at least 1."
  }
}

variable "object_users" {
  description = "Service accounts that read and write objects, by a static key, e.g. { api = \"galla-api@P.iam.gserviceaccount.com\" }. Keys must be known at plan time (emails may not be)."
  type        = map(string)
  default     = {}
}

variable "force_destroy" {
  description = "Allow terraform destroy to delete a bucket that still holds data. Default false: shop data is kept."
  type        = bool
  default     = false
}

variable "audio_web_origins" {
  description = "Dashboard and Expo web origins allowed to issue signed audio requests."
  type        = list(string)
  default     = []
}
