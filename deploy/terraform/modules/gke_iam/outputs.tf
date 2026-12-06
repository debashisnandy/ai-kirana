output "emails" {
  description = "Service account emails by workload: gateway, voice, transcript, analysis, record, dlq, migrate, keda, deploy, node."
  value       = { for k, sa in google_service_account.this : k => sa.email }
}

output "ksa_names" {
  description = "Kubernetes service account name per workload (annotated with iam.gke.io/gcp-service-account)."
  value       = { for k, a in local.accounts : k => a.ksa if a.ksa != "" }
}
