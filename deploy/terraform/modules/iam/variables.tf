variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "prefix" {
  description = "Prefix of the service account ids (6-21 characters with the suffixes), e.g. galla -> galla-api."
  type        = string
  default     = "galla"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{3,22}$", var.prefix))
    error_message = "prefix: lower-case letters, digits and hyphens, 4-23 characters, starting with a letter."
  }
}
