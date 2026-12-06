variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "prefix" {
  description = "Prefix of the service account ids, e.g. galla -> galla-gw."
  type        = string
  default     = "galla"
}

variable "namespaces" {
  description = "Kubernetes namespaces whose service accounts get Workload Identity, e.g. [\"galla\", \"galla-staging\"]."
  type        = list(string)
  default     = ["galla", "galla-staging"]
}

variable "data_bucket" {
  description = "Name of the data bucket (audio, transcripts, analysis objects)."
  type        = string
}

variable "repository_location" {
  description = "Artifact Registry location, e.g. asia-south1."
  type        = string
}

variable "repository_name" {
  description = "Artifact Registry repository id, e.g. galla."
  type        = string
}

variable "build_service_account" {
  description = "Email of the existing Cloud Build account (iam module), which creates Cloud Deploy releases."
  type        = string
}

variable "gateway_secrets" {
  description = "Existing secret ids the gateway reads, by a static key, e.g. { jwt = \"galla-jwt-secret\" }."
  type        = map(string)
  default     = {}
}
