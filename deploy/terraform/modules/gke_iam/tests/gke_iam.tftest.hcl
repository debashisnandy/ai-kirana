# Offline tests of the GKE identities (Google provider mocked).

mock_provider "google" {
  mock_resource "google_service_account" {
    defaults = {
      name  = "projects/galla-demo-123/serviceAccounts/mock@galla-demo-123.iam.gserviceaccount.com"
      email = "mock@galla-demo-123.iam.gserviceaccount.com"
    }
  }
}

variables {
  project_id            = "galla-demo-123"
  data_bucket           = "galla-demo-123-galla-data"
  repository_location   = "asia-south1"
  repository_name       = "galla"
  build_service_account = "galla-build@galla-demo-123.iam.gserviceaccount.com"
  gateway_secrets       = { jwt = "galla-jwt-secret" }
}

run "least_privilege" {
  command = apply

  assert {
    condition     = length(google_service_account.this) == 10
    error_message = "one account per workload"
  }
  assert {
    condition = alltrue([for m in google_project_iam_member.this : !contains([
      "roles/owner", "roles/editor", "roles/storage.admin", "roles/cloudsql.admin", "roles/iam.serviceAccountAdmin", "roles/secretmanager.admin",
    ], m.role)])
    error_message = "no broad role is granted"
  }
  assert {
    condition     = google_service_account_iam_member.workload_identity["record/galla"].member == "serviceAccount:galla-demo-123.svc.id.goog[galla/record-service]"
    error_message = "record-service KSA in galla is bound to galla-record"
  }
  assert {
    condition     = length([for k, v in google_service_account_iam_member.workload_identity : k if startswith(k, "gateway/")]) == 2
    error_message = "the gateway is bound once per namespace (prod and staging)"
  }
  assert {
    condition     = alltrue([for k, v in google_service_account_iam_member.workload_identity : length(regexall("\\[[a-z-]+/[a-z-]+\\]$", v.member)) == 1])
    error_message = "every binding names exactly one namespace/KSA pair"
  }
  assert {
    condition     = !contains(keys(google_service_account_iam_member.workload_identity), "deploy/galla") && !contains(keys(google_service_account_iam_member.workload_identity), "node/galla")
    error_message = "deploy and node accounts are not pod identities"
  }
  assert {
    condition     = google_service_account_iam_member.workload_identity["keda/keda"].member == "serviceAccount:galla-demo-123.svc.id.goog[keda/keda-operator]"
    error_message = "KEDA operator identity"
  }
  assert {
    condition     = toset([for k, m in google_project_iam_member.this : split("-", k)[0] if m.role == "roles/aiplatform.user"]) == toset(["voice", "transcript", "analysis"])
    error_message = "only the model callers use Vertex AI"
  }
  assert {
    condition     = toset([for k, m in google_project_iam_member.this : split("-", k)[0] if m.role == "roles/cloudsql.client"]) == toset(["gateway", "record", "analysis", "dlq", "migrate"])
    error_message = "voice and transcript have no database access"
  }
  assert {
    condition     = alltrue([for m in google_storage_bucket_iam_member.data : m.role == "roles/storage.objectUser"]) && !contains(keys(google_storage_bucket_iam_member.data), "dlq")
    error_message = "object access only, and not for the dlq-handler"
  }
  assert {
    condition     = google_service_account_iam_member.gateway_signs_as_itself.role == "roles/iam.serviceAccountTokenCreator"
    error_message = "the gateway signs URLs as itself"
  }
  assert {
    condition     = keys(google_secret_manager_secret_iam_member.gateway) == ["jwt"]
    error_message = "gateway reads only the secrets it is given"
  }
}
