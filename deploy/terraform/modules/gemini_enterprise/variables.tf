variable "project_id" {
  description = "Project of the Gemini Enterprise app, e.g. galla-demo-123."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id: a Google Cloud project id."
  }
}

variable "location" {
  description = "Gemini Enterprise app location: global, us or eu."
  type        = string
  default     = "global"

  validation {
    condition     = contains(["global", "us", "eu"], var.location)
    error_message = "location: global, us or eu."
  }
}

variable "app_id" {
  description = "Gemini Enterprise app (engine) id, e.g. galla-app_1733400000. Empty: skip registration."
  type        = string
  default     = ""

  validation {
    condition     = var.app_id == "" || can(regex("^[a-z0-9][a-z0-9_-]{0,62}$", var.app_id))
    error_message = "app_id: lower-case letters, digits, '-' or '_' (up to 63), or empty."
  }
}

variable "reasoning_engine" {
  description = "Agent Engine resource name, e.g. projects/P/locations/asia-south1/reasoningEngines/123."
  type        = string

  validation {
    condition     = can(regex("^projects/[a-z0-9-]+/locations/[a-z0-9-]+/reasoningEngines/[0-9]+$", var.reasoning_engine))
    error_message = "reasoning_engine: projects/P/locations/L/reasoningEngines/ID."
  }
}

variable "display_name" {
  description = "Agent name shown in Gemini Enterprise, e.g. Galla Assistant."
  type        = string
  default     = "Galla Assistant"

  validation {
    condition     = can(regex("^[A-Za-z0-9 ._-]{1,64}$", var.display_name))
    error_message = "display_name: 1-64 letters, digits, spaces, '.', '_' or '-'."
  }
}

variable "agent_dir" {
  description = "Path to the agent/ folder of the repo (holds deploy/register_gemini_enterprise.py), e.g. ../../../../agent."
  type        = string
}

variable "python" {
  description = "Python interpreter with httpx installed, e.g. python3 or deploy/.venv/bin/python."
  type        = string
  default     = "python3"
}
