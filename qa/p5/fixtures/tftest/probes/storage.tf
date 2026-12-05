# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_bucket" {
  value     = google_storage_bucket.data
  sensitive = true
}
output "qa_members" {
  value     = google_storage_bucket_iam_member.users
  sensitive = true
}
