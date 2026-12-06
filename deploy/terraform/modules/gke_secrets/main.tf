# Secrets added by the GKE track (execution-plan P16), replicated only in var.region (ADR-002).
#
#   <prefix>-gemini-decisions-api-key - Gemini Developer API key for the Decisions API (U9). Only
#        transcript-service reads it. Terraform creates the secret only: its value is added by
#        make decisions-key straight from the Keychain item galla-decisions-api-key with gcloud, so
#        the key is never in Terraform state, a file or a command line. Until then
#        transcript-service refuses to start in staging/prod.
#   <prefix>-internal-api-token       - X-Internal-Token of the cluster-internal HTTP calls
#        (execution-plan §3.8). Generated here; read by the services that call or serve them.

resource "random_password" "internal" {
  length  = 48
  special = false
}

resource "google_secret_manager_secret" "this" {
  for_each = toset(["gemini-decisions-api-key", "internal-api-token"])

  project   = var.project_id
  secret_id = "${var.prefix}-${each.key}"

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }
}

resource "google_secret_manager_secret_version" "internal" {
  secret      = google_secret_manager_secret.this["internal-api-token"].id
  secret_data = random_password.internal.result
}

resource "google_secret_manager_secret_iam_member" "decisions" {
  project   = var.project_id
  secret_id = google_secret_manager_secret.this["gemini-decisions-api-key"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${var.decisions_reader}"
}

resource "google_secret_manager_secret_iam_member" "internal" {
  for_each = var.internal_token_readers

  project   = var.project_id
  secret_id = google_secret_manager_secret.this["internal-api-token"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${each.value}"
}
