variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "authorized_domains" {
  description = "Domains allowed to run Google sign-in, e.g. [\"localhost\", \"galla-web-123.asia-south1.run.app\", \"galla-demo-123.firebaseapp.com\"]."
  type        = list(string)

  validation {
    condition     = length(var.authorized_domains) > 0 && alltrue([for d in var.authorized_domains : can(regex("^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$", d))])
    error_message = "authorized_domains: host names only (no scheme, port or path), at least one."
  }
}

variable "allowed_referrers" {
  description = "Web pages that may use the browser API key, e.g. [\"https://galla-web-123.asia-south1.run.app/*\"]."
  type        = list(string)

  validation {
    condition     = length(var.allowed_referrers) > 0 && alltrue([for r in var.allowed_referrers : can(regex("^https?://[^/*\\s]+/\\*$", r))])
    error_message = "allowed_referrers: entries like https://host/* (at least one)."
  }
}

variable "api_key_name" {
  description = "Resource id of the browser API key, e.g. galla-web-identity."
  type        = string
  default     = "galla-web-identity"

  validation {
    condition     = can(regex("^[a-z0-9-]{1,63}$", var.api_key_name))
    error_message = "api_key_name: lower-case letters, digits and '-' (up to 63)."
  }
}

variable "google_oauth_client_id" {
  description = "OAuth web client id of the Google provider (execution-plan §5 U4), e.g. 1234-abc.apps.googleusercontent.com. Empty: no Google provider yet."
  type        = string
  default     = ""

  validation {
    condition     = var.google_oauth_client_id == "" || can(regex("^[0-9]+-[a-z0-9]+\\.apps\\.googleusercontent\\.com$", var.google_oauth_client_id))
    error_message = "google_oauth_client_id: an OAuth client id such as 1234-abc.apps.googleusercontent.com, or empty."
  }
}

variable "google_oauth_client_secret" {
  description = "Secret of that OAuth client. Pass as TF_VAR_google_oauth_client_secret (from the Keychain); never in a tfvars file."
  type        = string
  default     = ""
  sensitive   = true

  validation {
    condition     = trimspace(var.google_oauth_client_secret) == var.google_oauth_client_secret
    error_message = "google_oauth_client_secret: no leading or trailing spaces."
  }
}

variable "judge_password_enabled" {
  description = "Enable the email/password provider for the configured prototype judge and create a native Firebase Auth API key."
  type        = bool
  default     = false
}
