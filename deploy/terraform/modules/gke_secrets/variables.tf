variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Only replica location of the secrets, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "prefix" {
  description = "Prefix of the secret ids, e.g. galla."
  type        = string
  default     = "galla"
}

variable "decisions_reader" {
  description = "Email of the only reader of the Decisions API key (transcript-service)."
  type        = string
}

variable "internal_token_readers" {
  description = "Readers of the internal token, by a static key, e.g. { gateway = \"galla-gw@P.iam.gserviceaccount.com\" }."
  type        = map(string)
  default     = {}
}
