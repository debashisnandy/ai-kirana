output "repository_url" {
  description = "Image path prefix, e.g. asia-south1-docker.pkg.dev/P/galla (append /galla-api:TAG)."
  value       = "${google_artifact_registry_repository.images.location}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

output "repository_id" {
  description = "Repository id, for the Cloud Build _REPO substitution."
  value       = google_artifact_registry_repository.images.repository_id
}

output "source_bucket" {
  description = "Bucket for gcloud builds submit --gcs-source-staging-dir."
  value       = google_storage_bucket.source.name
}
