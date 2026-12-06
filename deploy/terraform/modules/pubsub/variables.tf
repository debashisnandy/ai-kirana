variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "project_number" {
  description = "Project number, for the Pub/Sub service agent, e.g. 745541647796."
  type        = string
}

variable "region" {
  description = "Only region where messages are stored, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "prefix" {
  description = "Name prefix of every topic and subscription: \"\" for production, \"stg-\" for staging."
  type        = string
  default     = ""

  validation {
    condition     = contains(["", "stg-"], var.prefix)
    error_message = "prefix: \"\" or \"stg-\" (backend internal/events.StagingPrefix)."
  }
}

variable "workloads" {
  description = "Service account emails by workload: gateway, voice, transcript, analysis, record, dlq, keda."
  type        = map(string)

  validation {
    condition     = alltrue([for k in ["gateway", "voice", "transcript", "analysis", "record", "dlq", "keda"] : contains(keys(var.workloads), k)])
    error_message = "workloads: needs gateway, voice, transcript, analysis, record, dlq and keda."
  }
}

variable "labels" {
  description = "Labels on topics and subscriptions, e.g. { app = \"galla\" }."
  type        = map(string)
  default     = {}
}
