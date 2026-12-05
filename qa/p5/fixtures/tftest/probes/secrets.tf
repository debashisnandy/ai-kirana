# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_secrets" {
  value     = google_secret_manager_secret.this
  sensitive = true
}
output "qa_jwt_members" {
  value     = google_secret_manager_secret_iam_member.jwt
  sensitive = true
}
output "qa_password_members" {
  value     = google_secret_manager_secret_iam_member.agent_password
  sensitive = true
}
