# Unit tests of the bootstrap (offline, Google provider mocked).

mock_provider "google" {}

variables {
  project_id   = "galla-demo-123"
  state_bucket = "galla-demo-123-galla-tfstate"
}

run "apis_and_state_bucket" {
  command = plan

  assert {
    condition     = alltrue([for s in ["aiplatform.googleapis.com", "run.googleapis.com", "artifactregistry.googleapis.com", "cloudbuild.googleapis.com", "secretmanager.googleapis.com", "storage.googleapis.com", "discoveryengine.googleapis.com", "identitytoolkit.googleapis.com", "securetoken.googleapis.com", "apikeys.googleapis.com"] : contains(keys(google_project_service.this), s)])
    error_message = "every API of execution-plan P5 step 1 is enabled"
  }
  assert {
    condition     = alltrue([for s in google_project_service.this : s.disable_on_destroy == false])
    error_message = "APIs stay on when bootstrap is destroyed"
  }
  assert {
    condition     = one(google_storage_bucket.state.versioning).enabled == true && google_storage_bucket.state.public_access_prevention == "enforced" && google_storage_bucket.state.force_destroy == false
    error_message = "the state bucket (holds secrets) is private, versioned and never force-destroyed"
  }
  assert {
    condition     = google_storage_bucket.state.location == "asia-south1"
    error_message = "state in Mumbai by default"
  }
}

run "rejects_bad_state_bucket" {
  command = plan
  variables {
    state_bucket = "Bad Bucket"
  }
  expect_failures = [var.state_bucket]
}
