output "bucket_name" {
  description = "Data bucket name, mounted by galla-api."
  value       = google_storage_bucket.data.name
}
