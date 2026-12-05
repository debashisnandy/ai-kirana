output "state_bucket" {
  description = "Bucket for the envs/demo backend: terraform init -backend-config=bucket=<this>."
  value       = google_storage_bucket.state.name
}
