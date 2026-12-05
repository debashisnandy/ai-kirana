# Unit tests of the image repository (offline, Google provider mocked).

mock_provider "google" {}

variables {
  project_id   = "galla-demo-123"
  region       = "asia-south1"
  writer_email = "galla-build@galla-demo-123.iam.gserviceaccount.com"
}

run "repository" {
  command = plan

  assert {
    condition     = google_artifact_registry_repository.images.format == "DOCKER" && google_artifact_registry_repository.images.location == "asia-south1"
    error_message = "Docker repository in Mumbai"
  }
  assert {
    condition     = google_artifact_registry_repository_iam_member.writer.role == "roles/artifactregistry.writer" && google_artifact_registry_repository_iam_member.writer.member == "serviceAccount:galla-build@galla-demo-123.iam.gserviceaccount.com"
    error_message = "only the build account can push"
  }
  assert {
    condition     = output.repository_url == "asia-south1-docker.pkg.dev/galla-demo-123/galla"
    error_message = "image path prefix"
  }
}

run "rejects_zero_keep" {
  command = plan
  variables {
    keep_versions = 0
  }
  expect_failures = [var.keep_versions]
}
