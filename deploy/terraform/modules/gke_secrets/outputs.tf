output "decisions_api_key_secret_id" {
  description = "Secret id of the Decisions API key."
  value       = google_secret_manager_secret.this["gemini-decisions-api-key"].secret_id
}

output "internal_token_secret_id" {
  description = "Secret id of the internal token."
  value       = google_secret_manager_secret.this["internal-api-token"].secret_id
}
