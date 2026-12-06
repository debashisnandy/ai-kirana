output "pipeline" {
  description = "Delivery pipeline name, for gcloud deploy releases create --delivery-pipeline."
  value       = google_clouddeploy_delivery_pipeline.this.name
}

output "targets" {
  description = "Target names by environment."
  value       = { for k, t in google_clouddeploy_target.this : k => t.name }
}

output "artifact_bucket" {
  description = "Bucket of rendered manifests."
  value       = google_storage_bucket.artifacts.name
}
