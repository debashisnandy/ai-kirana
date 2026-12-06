# Cloud Deploy pipeline of the GKE track (execution-plan P16): staging → approval → production
# canary. Releases are created by Cloud Build (make release); rendering uses deploy/skaffold.yaml
# with the profiles "staging" and "prod" (deploy/k8s/overlays).
#
#   * staging: namespace galla-staging, no approval. A release lands here first.
#   * prod:    namespace galla, require_approval (U10). Canary on the api-gateway Service:
#              25 % → 50 % → 100 %, with the verify step (deploy/smoke.sh) after each phase.
#   * Both targets reach the private cluster through its DNS-based endpoint (IAM-checked) and run
#     as the deploy account; render and deploy artifacts go to a private bucket.

resource "google_storage_bucket" "artifacts" {
  project  = var.project_id
  name     = "${var.project_id}-galla-deploy-artifacts"
  location = var.region

  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = true # rendered manifests only; every release re-creates them

  lifecycle_rule {
    condition {
      age = 30
    }
    action {
      type = "Delete"
    }
  }
}

# The deploy account writes rendered manifests and logs; Cloud Build uploads release sources.
resource "google_storage_bucket_iam_member" "artifacts" {
  for_each = { deploy = var.deploy_service_account, build = var.build_service_account }

  bucket = google_storage_bucket.artifacts.name
  role   = "roles/storage.objectUser"
  member = "serviceAccount:${each.value}"
}

# gcloud deploy releases create reads the destination bucket metadata before uploading source.
resource "google_storage_bucket_iam_member" "build_bucket_viewer" {
  bucket = google_storage_bucket.artifacts.name
  role   = "roles/storage.bucketViewer"
  member = "serviceAccount:${var.build_service_account}"
}

resource "google_clouddeploy_target" "this" {
  for_each = {
    staging = { approval = false, description = "Galla staging (namespace galla-staging)" }
    prod    = { approval = true, description = "Galla production (namespace galla), approval required (U10)" }
  }

  project          = var.project_id
  location         = var.region
  name             = "${var.prefix}-${each.key}"
  description      = each.value.description
  require_approval = each.value.approval

  gke {
    cluster      = var.cluster_id
    dns_endpoint = true
  }

  execution_configs {
    usages           = ["RENDER", "DEPLOY", "VERIFY"]
    service_account  = var.deploy_service_account
    artifact_storage = "gs://${google_storage_bucket.artifacts.name}"
  }
}

resource "google_clouddeploy_delivery_pipeline" "this" {
  project     = var.project_id
  location    = var.region
  name        = var.prefix
  description = "Galla GKE services: staging, then approved canary to production."

  serial_pipeline {
    stages {
      target_id = google_clouddeploy_target.this["staging"].name
      profiles  = ["staging"]
      strategy {
        standard {
          verify = true
        }
      }
    }
    stages {
      target_id = google_clouddeploy_target.this["prod"].name
      profiles  = ["prod"]
      strategy {
        canary {
          runtime_config {
            kubernetes {
              service_networking {
                service    = "api-gateway"
                deployment = "api-gateway"
              }
            }
          }
          canary_deployment {
            percentages = var.canary_percentages
            verify      = true
          }
        }
      }
    }
  }
}
