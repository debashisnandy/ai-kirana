variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Cloud Run region, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "name" {
  description = "Service name, e.g. galla-api. Part of the URL https://NAME-PROJECTNUMBER.REGION.run.app."
  type        = string

  validation {
    condition     = can(regex("^[a-z]([a-z0-9-]{0,47}[a-z0-9])?$", var.name))
    error_message = "name: lower-case letters, digits and hyphens, 1-49 characters, starting with a letter, not ending with a hyphen."
  }
}

variable "image" {
  description = "Full image reference with tag, e.g. asia-south1-docker.pkg.dev/P/galla/galla-api:3f2c1ab."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9.-]+(:[0-9]+)?/[a-z0-9._/-]+(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}|@sha256:[a-f0-9]{64})$", var.image))
    error_message = "image: a registry image with an explicit tag or digest (no implicit :latest)."
  }
  validation {
    condition     = !can(regex("(?i):latest$", var.image))
    error_message = "image: use the commit tag, not latest (a moving tag cannot be rolled back)."
  }
}

variable "port" {
  description = "Container port, e.g. 8080 (galla-api) or 5173 (galla-web)."
  type        = number

  validation {
    condition     = var.port >= 1 && var.port <= 65535 && floor(var.port) == var.port
    error_message = "port: 1-65535."
  }
}

variable "service_account_email" {
  description = "Runtime service account, e.g. galla-api@P.iam.gserviceaccount.com."
  type        = string
}

variable "env" {
  description = "Plain environment variables, e.g. { GEMINI_LOCATION = \"asia-south1\" }. Never secrets."
  type        = map(string)
  default     = {}
}

variable "secret_env" {
  description = "Environment variables read from Secret Manager, e.g. { JWT_SECRET = { secret = \"galla-jwt-secret\", version = \"latest\" } }."
  type = map(object({
    secret  = string
    version = optional(string, "latest")
  }))
  default = {}

  # A name in both maps would give the container two definitions of one variable.
  validation {
    condition     = length(setintersection(keys(var.env), keys(var.secret_env))) == 0
    error_message = "secret_env: a name may not also be in env (a secret must never have a plain value)."
  }
}

variable "min_instances" {
  description = "Minimum instances, e.g. 0 (scale to zero)."
  type        = number
  default     = 0
}

variable "max_instances" {
  description = "Maximum instances, e.g. 1 for galla-api (single writer of the file store)."
  type        = number
  default     = 1

  validation {
    condition     = var.max_instances >= 1 && floor(var.max_instances) == var.max_instances
    error_message = "max_instances: a whole number, at least 1."
  }
}

variable "cpu" {
  description = "CPU limit, e.g. 1."
  type        = string
  default     = "1"
}

variable "memory" {
  description = "Memory limit, e.g. 512Mi."
  type        = string
  default     = "512Mi"
}

variable "data_bucket" {
  description = "Bucket mounted read-write at data_mount_path, or null for none, e.g. galla-demo-123-galla-data."
  type        = string
  default     = null

  validation {
    condition     = var.data_bucket == null || can(regex("^[a-z0-9][a-z0-9_.-]{1,220}[a-z0-9]$", var.data_bucket))
    error_message = "data_bucket: a bucket name, or null for no volume (not an empty string)."
  }
}

variable "data_mount_path" {
  description = "Mount path of data_bucket, e.g. /app/data (backend WORKDIR /app + DATA_DIR=data)."
  type        = string
  default     = "/app/data"
}

variable "run_as_uid" {
  description = "uid/gid that owns the mounted files, e.g. 10001 (the app user of backend/Dockerfile)."
  type        = number
  default     = 10001
}

variable "public" {
  description = "Serve without an IAM invoker check, e.g. true for the demo API and web app (they have their own login or no data)."
  type        = bool
  default     = true
}

variable "deletion_protection" {
  description = "Block terraform destroy of the service, e.g. false for the demo so make cloud-down works."
  type        = bool
  default     = false
}

variable "labels" {
  description = "Labels, e.g. { app = \"galla\" }."
  type        = map(string)
  default     = {}
}
