output "uri" {
  description = "HTTPS URL of the service, e.g. https://galla-api-123456789.asia-south1.run.app."
  value       = google_cloud_run_v2_service.this.uri
}

output "name" {
  description = "Service name."
  value       = google_cloud_run_v2_service.this.name
}

output "urls" {
  description = "All URLs of the service, including the deterministic https://NAME-PROJECTNUMBER.REGION.run.app."
  value       = google_cloud_run_v2_service.this.urls
}
