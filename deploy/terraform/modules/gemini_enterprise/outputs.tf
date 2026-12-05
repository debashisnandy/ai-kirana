output "registered" {
  description = "True when a registration was requested (app_id set)."
  value       = length(terraform_data.registration) > 0
}
