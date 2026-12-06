terraform {
  required_version = ">= 1.9"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 8.12, < 9.0"
    }
    helm = {
      source  = "hashicorp/helm"
      version = ">= 3.0, < 4.0"
    }
  }

  # State next to envs/demo's, in the bootstrap bucket (make gke-infra passes -backend-config).
  backend "gcs" {
    prefix = "galla/demo-k8s"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}
