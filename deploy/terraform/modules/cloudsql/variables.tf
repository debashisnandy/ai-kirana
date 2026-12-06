variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Region of the instance and the secret replica, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "prefix" {
  description = "Prefix of the migrator secret id, e.g. galla -> galla-db-migrator-password."
  type        = string
  default     = "galla"
}

variable "name" {
  description = "Instance name, e.g. galla-pg."
  type        = string
  default     = "galla-pg"
}

variable "tier" {
  description = "Machine tier, e.g. db-custom-1-3840 (1 vCPU, 3.75 GB)."
  type        = string
  default     = "db-custom-1-3840"
}

variable "network_id" {
  description = "VPC id for the private IP."
  type        = string
}

variable "psa_connection" {
  description = "Private Service Access connection id from the network module (ordering only)."
  type        = string
}

variable "databases" {
  description = "Databases to create, e.g. [\"galla\", \"galla_staging\"]."
  type        = list(string)
  default     = ["galla", "galla_staging"]
}

variable "iam_users" {
  description = "Service accounts that log in with IAM, by a static key, e.g. { record = \"galla-record@P.iam.gserviceaccount.com\" }."
  type        = map(string)
  default     = {}
}

variable "migrator_reader" {
  description = "Email of the service account that may read the migrator password (the migrate Job)."
  type        = string
}

variable "deletion_protection" {
  description = "Refuse deletion of the instance, e.g. true."
  type        = bool
  default     = true
}
