# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_repo" {
  value     = google_artifact_registry_repository.images
  sensitive = true
}
output "qa_writer" {
  value     = google_artifact_registry_repository_iam_member.writer
  sensitive = true
}
