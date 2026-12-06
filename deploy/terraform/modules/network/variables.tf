variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Region of the subnet, router and NAT, e.g. asia-south1 (ADR-002)."
  type        = string
}

variable "prefix" {
  description = "Name prefix, e.g. galla -> galla-vpc."
  type        = string
  default     = "galla"
}

variable "nodes_cidr" {
  description = "Primary range of the GKE subnet (nodes), e.g. 10.10.0.0/20."
  type        = string
  default     = "10.10.0.0/20"

  validation {
    condition     = can(cidrhost(var.nodes_cidr, 0))
    error_message = "nodes_cidr: an IPv4 CIDR range."
  }
}

variable "pods_cidr" {
  description = "Secondary range for pods, e.g. 10.20.0.0/14."
  type        = string
  default     = "10.20.0.0/14"

  validation {
    condition     = can(cidrhost(var.pods_cidr, 0))
    error_message = "pods_cidr: an IPv4 CIDR range."
  }
}

variable "services_cidr" {
  description = "Secondary range for Kubernetes services, e.g. 10.24.0.0/20."
  type        = string
  default     = "10.24.0.0/20"

  validation {
    condition     = can(cidrhost(var.services_cidr, 0))
    error_message = "services_cidr: an IPv4 CIDR range."
  }
}
