# Service accounts of the demo deployment (execution-plan P5), one per workload, least privilege.
#
#   api   - Cloud Run galla-api: calls Gemini (Vertex AI User); bucket and secret access are
#           granted next to those resources (storage, secrets modules).
#   web   - Cloud Run galla-web: static files only, no project role.
#   agent - Agent Engine runtime of the Galla Assistant: Vertex AI User for the model; the
#           password secret is granted on the secret itself (secrets module).
#   build - Cloud Build (cloudbuild.yaml): writes logs. It reads the uploaded source from its
#           own bucket and pushes to the repository; both are granted on those resources only
#           (artifact_registry module).
#
# No project-wide storage role (QA D-95): it would let agent/build read the data bucket and the
# Terraform state bucket, whose state holds the secrets.

locals {
  accounts = {
    api   = { id = "${var.prefix}-api", name = "Galla API (Cloud Run)" }
    web   = { id = "${var.prefix}-web", name = "Galla web dashboard (Cloud Run)" }
    agent = { id = "${var.prefix}-agent", name = "Galla Assistant (Agent Engine)" }
    build = { id = "${var.prefix}-build", name = "Galla image build (Cloud Build)" }
  }

  # Project-level roles, as {account, role} pairs. No storage, secret or IAM role here.
  project_roles = {
    "api-aiplatform"   = { account = "api", role = "roles/aiplatform.user" }
    "agent-aiplatform" = { account = "agent", role = "roles/aiplatform.user" }
    "build-logs"       = { account = "build", role = "roles/logging.logWriter" }
  }
}

# One service account per workload; used by the Cloud Run services, Agent Engine and Cloud Build.
resource "google_service_account" "this" {
  for_each = local.accounts

  project      = var.project_id
  account_id   = each.value.id
  display_name = each.value.name
}

# Project roles listed in local.project_roles.
resource "google_project_iam_member" "this" {
  for_each = local.project_roles

  project = var.project_id
  role    = each.value.role
  member  = "serviceAccount:${google_service_account.this[each.value.account].email}"
}
