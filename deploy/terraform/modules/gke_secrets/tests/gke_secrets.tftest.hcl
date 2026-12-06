# Offline tests of the GKE secrets (Google provider mocked; random real).

mock_provider "google" {}

variables {
  project_id       = "galla-demo-123"
  region           = "asia-south1"
  decisions_reader = "galla-transcript@galla-demo-123.iam.gserviceaccount.com"
  internal_token_readers = {
    gateway    = "galla-gw@galla-demo-123.iam.gserviceaccount.com"
    transcript = "galla-transcript@galla-demo-123.iam.gserviceaccount.com"
  }
}

run "secrets_and_readers" {
  command = apply

  assert {
    condition     = toset(keys(google_secret_manager_secret.this)) == toset(["gemini-decisions-api-key", "internal-api-token"]) && google_secret_manager_secret_version.internal.secret == google_secret_manager_secret.this["internal-api-token"].id
    error_message = "both secrets exist; Terraform writes a version only for the internal token (the Decisions key comes from make decisions-key)"
  }
  assert {
    condition     = google_secret_manager_secret_iam_member.decisions.member == "serviceAccount:galla-transcript@galla-demo-123.iam.gserviceaccount.com"
    error_message = "only transcript-service reads the Decisions key"
  }
  assert {
    condition     = length(random_password.internal.result) == 48 && toset(keys(google_secret_manager_secret_iam_member.internal)) == toset(["gateway", "transcript"])
    error_message = "generated internal token for its readers"
  }
  assert {
    condition     = alltrue([for s in google_secret_manager_secret.this : s.replication[0].user_managed[0].replicas[0].location == "asia-south1"])
    error_message = "replicated only in Mumbai"
  }
}
