variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Region of the regional Autopilot cluster, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "name" {
  description = "Cluster name, e.g. galla."
  type        = string
  default     = "galla"
}

variable "network_id" {
  description = "VPC id from the network module."
  type        = string
}

variable "subnet_id" {
  description = "Subnet id from the network module."
  type        = string
}

variable "pods_range_name" {
  description = "Secondary range name for pods, e.g. pods."
  type        = string
}

variable "services_range_name" {
  description = "Secondary range name for services, e.g. services."
  type        = string
}

variable "node_service_account" {
  description = "Email of the node service account, e.g. galla-gke-node@P.iam.gserviceaccount.com."
  type        = string
}

variable "deletion_protection" {
  description = "Refuse terraform destroy of the cluster, e.g. true."
  type        = bool
  default     = true
}
