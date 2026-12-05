terraform {
  required_version = ">= 1.9"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 8.12, < 9.0"
    }
  }
  # Local state on purpose: this creates the bucket that holds the state of envs/demo.
}

provider "google" {
  project = var.project_id
  region  = var.region
}
