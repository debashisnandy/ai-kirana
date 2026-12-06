output "keda_status" {
  description = "Helm release status of KEDA, e.g. deployed."
  value       = helm_release.keda.status
}
