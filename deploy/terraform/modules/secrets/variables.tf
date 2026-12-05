variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Only replica location of the secrets, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "prefix" {
  description = "Prefix of the secret ids, e.g. galla -> galla-jwt-secret."
  type        = string
  default     = "galla"

  validation {
    condition     = can(regex("^[A-Za-z0-9_-]{1,200}$", var.prefix))
    error_message = "prefix: letters, digits, '-' or '_'."
  }
}

variable "agent_password" {
  description = "Password of the agent's service login to the Galla API, e.g. a 20+ character random value. Pass as TF_VAR_agent_password; never in a tfvars file."
  type        = string
  sensitive   = true

  validation {
    condition     = length(var.agent_password) >= 8 && trimspace(var.agent_password) == var.agent_password
    error_message = "agent_password: at least 8 characters, no leading or trailing spaces."
  }
}

variable "jwt_accessors" {
  description = "Service accounts that read the JWT secret, by a static key, e.g. { api = \"galla-api@P.iam.gserviceaccount.com\" }."
  type        = map(string)
  default     = {}
}

variable "agent_password_accessors" {
  description = "Service accounts that read the agent password, by a static key, e.g. { agent = \"galla-agent@P.iam.gserviceaccount.com\" }."
  type        = map(string)
  default     = {}
}
