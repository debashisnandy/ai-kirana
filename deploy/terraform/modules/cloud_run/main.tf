# One Cloud Run service (used twice by envs/demo: galla-api and galla-web).
#
# * Public by URL (invoker IAM check disabled): the API has its own login and shop isolation,
#   the web app is static. Disabling the check, instead of granting allUsers, also works in
#   organisations that forbid allUsers bindings.
# * Optional Cloud Storage volume (galla-api: DATA_DIR on the data bucket). The backend's file
#   store assumes one writer, so a mounted bucket requires max_instances = 1 (precondition).
#   The limit is set on the service as well as on the revision: the service limit counts all
#   revisions that receive traffic together, so a new revision does not add a second instance
#   (QA D-117). Requests still running on the old revision finish during a rollout.
# * Secrets come from Secret Manager as env vars; their values are never in this module.

locals {
  has_volume = var.data_bucket != null
}

resource "google_cloud_run_v2_service" "this" {
  project              = var.project_id
  location             = var.region
  name                 = var.name
  ingress              = "INGRESS_TRAFFIC_ALL"
  invoker_iam_disabled = var.public
  deletion_protection  = var.deletion_protection
  labels               = var.labels

  # Combined limit for all revisions receiving traffic (the template limit is per revision).
  scaling {
    max_instance_count = var.max_instances
  }

  template {
    service_account = var.service_account_email
    # Cloud Storage volumes need the second-generation execution environment.
    execution_environment = local.has_volume ? "EXECUTION_ENVIRONMENT_GEN2" : null

    scaling {
      min_instance_count = var.min_instances
      max_instance_count = var.max_instances
    }

    containers {
      image = var.image

      ports {
        container_port = var.port
      }

      resources {
        limits = {
          cpu    = var.cpu
          memory = var.memory
        }
      }

      dynamic "env" {
        for_each = var.env
        content {
          name  = env.key
          value = env.value
        }
      }

      dynamic "env" {
        for_each = var.secret_env
        content {
          name = env.key
          value_source {
            secret_key_ref {
              secret  = env.value.secret
              version = env.value.version
            }
          }
        }
      }

      # Both images answer GET /healthz (backend and nginx); traffic waits for it.
      startup_probe {
        http_get {
          path = "/healthz"
          port = var.port
        }
        period_seconds    = 3
        failure_threshold = 20
      }

      dynamic "volume_mounts" {
        for_each = local.has_volume ? [1] : []
        content {
          name       = "data"
          mount_path = var.data_mount_path
        }
      }
    }

    dynamic "volumes" {
      for_each = local.has_volume ? [1] : []
      content {
        name = "data"
        gcs {
          bucket    = var.data_bucket
          read_only = false
          # The container runs as a non-root user (uid 10001 in backend/Dockerfile).
          mount_options = ["uid=${var.run_as_uid}", "gid=${var.run_as_uid}", "implicit-dirs"]
        }
      }
    }
  }

  lifecycle {
    precondition {
      condition     = !local.has_volume || var.max_instances == 1
      error_message = "A service with a mounted data bucket must have max_instances = 1 (the backend file store has a single writer)."
    }
  }
}
