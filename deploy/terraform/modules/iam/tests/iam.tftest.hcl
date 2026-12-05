# Unit tests of the service accounts (offline, Google provider mocked).

mock_provider "google" {}

variables {
  project_id = "galla-demo-123"
}

run "accounts_and_roles" {
  command = plan

  assert {
    condition     = toset(keys(google_service_account.this)) == toset(["api", "web", "agent", "build"])
    error_message = "one account per workload"
  }
  assert {
    condition     = google_service_account.this["api"].account_id == "galla-api"
    error_message = "account ids are <prefix>-<workload>"
  }
  assert {
    condition     = length([for m in google_project_iam_member.this : m if contains(["roles/owner", "roles/editor", "roles/storage.admin", "roles/secretmanager.admin", "roles/iam.serviceAccountUser"], m.role)]) == 0
    error_message = "no broad project role"
  }
  assert {
    condition     = length([for k, m in google_project_iam_member.this : k if startswith(k, "web-")]) == 0
    error_message = "galla-web has no project role"
  }
}

run "rejects_bad_prefix" {
  command = plan
  variables {
    prefix = "G"
  }
  expect_failures = [var.prefix]
}
