# Secrets of the demo deployment (Secret Manager, replicated only in var.region, ADR-002).
#
#   <prefix>-jwt-secret      - signs galla-api session tokens. Generated here; read by galla-api.
#   <prefix>-agent-password  - login of the Galla Assistant to the API. Read by Agent Engine at
#                              runtime (never packaged with the agent, QA D-73).
#
# Secret values are in the Terraform state: the state bucket must stay private (bootstrap).

# 48 random characters: well above the backend's 16-character minimum (config.WeakSecret).
resource "random_password" "jwt" {
  length  = 48
  special = false
}

resource "google_secret_manager_secret" "this" {
  for_each = toset(["jwt-secret", "agent-password"])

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

# Current JWT secret for galla-api.
resource "google_secret_manager_secret_version" "jwt" {
  secret      = google_secret_manager_secret.this["jwt-secret"].id
  secret_data = random_password.jwt.result
}

# Password of the agent's service login (var.agent_password, passed as TF_VAR_agent_password).
resource "google_secret_manager_secret_version" "agent_password" {
  secret      = google_secret_manager_secret.this["agent-password"].id
  secret_data = var.agent_password
}

# Read access, per secret, for the identities that use it.
resource "google_secret_manager_secret_iam_member" "jwt" {
  for_each = var.jwt_accessors

  project   = var.project_id
  secret_id = google_secret_manager_secret.this["jwt-secret"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${each.value}"
}

resource "google_secret_manager_secret_iam_member" "agent_password" {
  for_each = var.agent_password_accessors

  project   = var.project_id
  secret_id = google_secret_manager_secret.this["agent-password"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${each.value}"
}
