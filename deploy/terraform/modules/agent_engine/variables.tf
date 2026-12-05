variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Agent Engine region, e.g. asia-south1 (ADR-002; confirm availability in P9)."
  type        = string
}

variable "display_name" {
  description = "Display name, e.g. Galla Assistant."
  type        = string
  default     = "Galla Assistant"
}

variable "agent_dir" {
  description = "Path to the agent/ folder of the repo (holds galla_agent/ and requirements.txt), e.g. ../../../../agent."
  type        = string
}

variable "archive_path" {
  description = "Where the source tar.gz is written before upload, e.g. .build/galla-agent-source.tar.gz (git-ignored)."
  type        = string
}

variable "service_account_email" {
  description = "Runtime service account, e.g. galla-agent@P.iam.gserviceaccount.com (needs the password secret)."
  type        = string
}

variable "env" {
  description = "Agent settings read by galla_agent.config: GALLA_API_URL, GALLA_API_EMAIL, GALLA_SHOP_ID, GALLA_AGENT_MODEL."
  type        = map(string)

  validation {
    condition = alltrue([
      for k in ["GALLA_API_URL", "GALLA_API_EMAIL", "GALLA_SHOP_ID"] : trimspace(lookup(var.env, k, "")) != ""
    ])
    error_message = "env must set GALLA_API_URL, GALLA_API_EMAIL and GALLA_SHOP_ID."
  }
  validation {
    condition = (
      can(regex("^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?$", lookup(var.env, "GALLA_API_URL", ""))) &&
      alltrue([for p in regexall(":([0-9]{1,5})$", lookup(var.env, "GALLA_API_URL", "")) : tonumber(p[0]) >= 1 && tonumber(p[0]) <= 65535])
    )
    error_message = "GALLA_API_URL must be https://host[:port] with a port 1-65535 (same rule as the agent's config)."
  }
  validation {
    condition     = !contains(keys(var.env), "GALLA_API_PASSWORD")
    error_message = "GALLA_API_PASSWORD must not be a plain env var; it comes from password_secret_id."
  }
}

variable "password_secret_id" {
  description = "Secret Manager secret id of the agent's service password, e.g. galla-agent-password."
  type        = string
}

variable "password_secret_version" {
  description = "Version of the password secret to read, e.g. 3 (envs/demo passes the version it created) or latest."
  type        = string
  default     = "latest"

  validation {
    # Real values are a version number or "latest"; only the form is checked (no path, no spaces).
    condition     = can(regex("^[A-Za-z0-9]{1,32}$", var.password_secret_version))
    error_message = "password_secret_version: a version number such as 3, or latest."
  }
}

variable "agent_modules" {
  description = "Files of the galla_agent package to upload, e.g. [\"__init__.py\", \"agent.py\"]. Must match galla_agent/*.py exactly."
  type        = list(string)
  default     = ["__init__.py", "agent.py", "client.py", "config.py", "queries.py", "tools.py"]

  validation {
    condition     = alltrue([for m in var.agent_modules : can(regex("^[a-z_][a-z0-9_]*\\.py$", m))])
    error_message = "agent_modules: plain module file names such as agent.py (no paths)."
  }
}

variable "python_version" {
  description = "Python runtime, e.g. 3.12 (same as agent/Dockerfile)."
  type        = string
  default     = "3.12"
}

variable "min_instances" {
  description = "Instances kept warm, e.g. 1 (avoids a cold start during the demo)."
  type        = number
  default     = 1
}

variable "max_instances" {
  description = "Maximum instances, e.g. 2."
  type        = number
  default     = 2

  validation {
    condition     = var.max_instances >= 1 && floor(var.max_instances) == var.max_instances
    error_message = "max_instances: a whole number, at least 1."
  }
}
