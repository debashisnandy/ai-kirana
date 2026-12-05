# Build inputs and outputs of cloudbuild.yaml:
#   * Docker repository for the galla-api and galla-web images (pushed by Cloud Build, pulled by
#     Cloud Run). Images are tagged with the git commit; old versions are cleaned up.
#   * Source bucket: `gcloud builds submit --gcs-source-staging-dir` uploads the repo here, and
#     only the build account may read it (instead of a project-wide storage role, QA D-95).

resource "google_artifact_registry_repository" "images" {
  project       = var.project_id
  location      = var.region
  repository_id = var.repository_id
  format        = "DOCKER"
  description   = "Galla AI container images (galla-api, galla-web)"

  # Keep the newest versions of each image; delete untagged layers after a week.
  cleanup_policy_dry_run = false
  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = var.keep_versions
    }
  }
  cleanup_policies {
    id     = "delete-untagged"
    action = "DELETE"
    condition {
      tag_state  = "UNTAGGED"
      older_than = "604800s"
    }
  }
}

# Push rights for the build service account only (Cloud Run pulls through its service agent).
resource "google_artifact_registry_repository_iam_member" "writer" {
  project    = var.project_id
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = "serviceAccount:${var.writer_email}"
}

locals {
  source_bucket = var.source_bucket_name != "" ? var.source_bucket_name : "${var.project_id}-galla-build"
}

# Uploaded build sources (make images). Private; sources are deleted after a week.
resource "google_storage_bucket" "source" {
  project  = var.project_id
  name     = local.source_bucket
  location = var.region

  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = true # only copies of the repo, re-uploaded by every build

  lifecycle_rule {
    condition {
      age = 7
    }
    action {
      type = "Delete"
    }
  }
}

# The build account reads the uploaded source; nobody else gets access through Terraform.
resource "google_storage_bucket_iam_member" "source_reader" {
  bucket = google_storage_bucket.source.name
  role   = "roles/storage.objectViewer"
  member = "serviceAccount:${var.writer_email}"
}
