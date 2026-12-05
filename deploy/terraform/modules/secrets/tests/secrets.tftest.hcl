# Unit tests of the secrets (offline, Google provider mocked; random provider real).

mock_provider "google" {}

variables {
  project_id               = "galla-demo-123"
  region                   = "asia-south1"
  agent_password           = "demo-pass-1234"
  jwt_accessors            = { api = "galla-api@galla-demo-123.iam.gserviceaccount.com" }
  agent_password_accessors = { agent = "galla-agent@galla-demo-123.iam.gserviceaccount.com" }
}

run "secrets_and_access" {
  command = apply

  assert {
    condition     = output.jwt_secret_id == "galla-jwt-secret" && output.agent_password_secret_id == "galla-agent-password"
    error_message = "secret ids"
  }
  assert {
    condition     = length(random_password.jwt.result) == 48
    error_message = "JWT secret is 48 characters (backend minimum 16)"
  }
  assert {
    condition     = alltrue([for s in google_secret_manager_secret.this : s.replication[0].user_managed[0].replicas[0].location == "asia-south1" && length(s.replication[0].user_managed[0].replicas) == 1])
    error_message = "secrets are replicated only in the region (ADR-002)"
  }
  assert {
    condition     = keys(google_secret_manager_secret_iam_member.jwt) == ["api"] && keys(google_secret_manager_secret_iam_member.agent_password) == ["agent"]
    error_message = "each secret is readable only by its own workload"
  }
}

run "rejects_padded_password" {
  command = plan
  variables {
    agent_password = " demo-pass-1234 "
  }
  expect_failures = [var.agent_password]
}
