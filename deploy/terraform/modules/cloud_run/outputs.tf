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

output "env_names" {
  description = "Names of the plain environment variables (no values), e.g. for tests and reviews."
  value       = toset(keys(var.env))
}

output "secret_env_names" {
  description = "Names of the environment variables read from Secret Manager (no values)."
  value       = toset(keys(var.secret_env))
}
