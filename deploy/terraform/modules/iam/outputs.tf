output "emails" {
  description = "Service account emails by workload: api, web, agent, build."
  value       = { for k, sa in google_service_account.this : k => sa.email }
}

output "ids" {
  description = "Service account resource ids (projects/P/serviceAccounts/EMAIL) by workload, for gcloud --service-account."
  value       = { for k, sa in google_service_account.this : k => sa.id }
}
