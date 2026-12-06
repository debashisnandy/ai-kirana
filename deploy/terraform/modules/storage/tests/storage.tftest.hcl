# Unit tests of the data bucket (offline, Google provider mocked).

mock_provider "google" {}

variables {
  project_id   = "galla-demo-123"
  region       = "asia-south1"
  bucket_name  = "galla-demo-123-galla-data"
  object_users = { api = "galla-api@galla-demo-123.iam.gserviceaccount.com" }
}

run "defaults" {
  command = plan

  assert {
    condition     = google_storage_bucket.data.location == "asia-south1" && google_storage_bucket.data.public_access_prevention == "enforced" && google_storage_bucket.data.uniform_bucket_level_access == true
    error_message = "private bucket in Mumbai with uniform IAM"
  }
  assert {
    condition     = google_storage_bucket.data.force_destroy == false
    error_message = "shop data is kept on destroy by default"
  }
  assert {
    condition     = one([for r in google_storage_bucket.data.lifecycle_rule : one(r.condition).matches_prefix if one(r.action).type == "Delete"]) == tolist(["audio/"]) && one([for r in google_storage_bucket.data.lifecycle_rule : one(r.condition).age]) == 30
    error_message = "only audio/ is deleted, after 30 days (store.json never)"
  }
  assert {
    condition     = google_storage_bucket_iam_member.users["api"].role == "roles/storage.objectUser"
    error_message = "galla-api gets object read/write, not bucket admin"
  }
}

run "rejects_goog_prefix" {
  command = plan
  variables {
    bucket_name = "google-data"
  }
  expect_failures = [var.bucket_name]
}

run "rejects_zero_retention" {
  command = plan
  variables {
    audio_retention_days = 0
  }
  expect_failures = [var.audio_retention_days]
}

run "signed_uploads_allow_only_web_origins" {
  command = plan
  variables {
    audio_web_origins = ["https://galla-ai.in", "https://www.galla-ai.in", "https://m.galla-ai.in"]
  }
  assert {
    condition = (
      toset(one(google_storage_bucket.data.cors).origin) == toset(var.audio_web_origins) &&
      toset(one(google_storage_bucket.data.cors).method) == toset(["GET", "PUT"]) &&
      contains(one(google_storage_bucket.data.cors).response_header, "x-goog-content-length-range") &&
      google_storage_bucket.data.public_access_prevention == "enforced"
    )
    error_message = "signed browser uploads require the public app origins and bound headers with the bucket kept private"
  }
}
