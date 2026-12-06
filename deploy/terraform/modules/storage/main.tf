# Data bucket of the Galla API. Cloud Run mounts it at DATA_DIR (Cloud Storage FUSE), so the
# backend's file store (store.json) and the uploaded audio survive restarts. With
# max-instances=1 on galla-api there is a single writer (cloud_run module).
#
# Audio is personal data (ADR-030): files under audio/ are deleted after var.audio_retention_days.
# store.json (khata records, owner approvals) is never deleted by lifecycle rules.

resource "google_storage_bucket" "data" {
  project  = var.project_id
  name     = var.bucket_name
  location = var.region # ADR-002: data stays in Mumbai

  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  # Destroying the bucket deletes shop data: only when explicitly allowed (cloud-down keeps it).
  force_destroy = var.force_destroy

  # The XML API checks the browser origin and the headers bound to the signed PUT.
  dynamic "cors" {
    for_each = length(var.audio_web_origins) == 0 ? [] : [var.audio_web_origins]
    content {
      origin          = cors.value
      method          = ["GET", "PUT"]
      response_header = ["Content-Type", "Range", "x-goog-content-length-range"]
      max_age_seconds = 900
    }
  }

  lifecycle_rule {
    condition {
      age            = var.audio_retention_days
      matches_prefix = ["audio/"]
    }
    action {
      type = "Delete"
    }
  }
}

# Read and write objects (no bucket admin) for the identities that mount the bucket: galla-api.
resource "google_storage_bucket_iam_member" "users" {
  for_each = var.object_users

  bucket = google_storage_bucket.data.name
  role   = "roles/storage.objectUser"
  member = "serviceAccount:${each.value}"
}
