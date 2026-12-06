# Bootstrap (make cloud-up step 1, run once per project): the APIs the demo needs and the
# private, versioned bucket that holds the Terraform state of envs/demo.
#
# The state contains secrets (JWT secret, agent password), so the bucket has no public access
# and uniform IAM; versioning keeps earlier states for recovery.

locals {
  # Services used by envs/demo, Cloud Build, Agent Engine and Gemini Enterprise.
  services = toset([
    "aiplatform.googleapis.com",           # Gemini models, Agent Engine
    "apikeys.googleapis.com",              # browser key of the sign-in SDK (identity_platform)
    "artifactregistry.googleapis.com",     # container images
    "cloudbuild.googleapis.com",           # image build (cloudbuild.yaml)
    "cloudresourcemanager.googleapis.com", # project IAM bindings
    "discoveryengine.googleapis.com",      # Gemini Enterprise agent registration
    "iam.googleapis.com",                  # service accounts
    "identitytoolkit.googleapis.com",      # Identity Platform sign-in
    "run.googleapis.com",                  # galla-api, galla-web
    "secretmanager.googleapis.com",        # JWT secret, agent password
    "securetoken.googleapis.com",          # Firebase Auth token refresh
    "storage.googleapis.com",              # data bucket, state bucket
  ])
}

resource "google_project_service" "this" {
  for_each = local.services

  project = var.project_id
  service = each.value
  # Keep the APIs on destroy: turning them off can break other resources in the project.
  disable_on_destroy = false
}

# Remote state of envs/demo (backend "gcs", prefix galla/demo).
resource "google_storage_bucket" "state" {
  project  = var.project_id
  name     = var.state_bucket
  location = var.region

  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false

  versioning {
    enabled = true
  }

  # Old state versions are kept for 30 days, then deleted (the live version is never deleted).
  lifecycle_rule {
    condition {
      days_since_noncurrent_time = 30
      with_state                 = "ARCHIVED"
    }
    action {
      type = "Delete"
    }
  }

  depends_on = [google_project_service.this]
}

# ADR-002 (Q-2): the state (which holds secrets) stays in Mumbai; another region is accepted but
# every plan prints this warning.
check "adr_002_residency" {
  assert {
    condition     = var.region == "asia-south1"
    error_message = "ADR-002: the state bucket region (${var.region}) should be asia-south1 (Mumbai)."
  }
}
