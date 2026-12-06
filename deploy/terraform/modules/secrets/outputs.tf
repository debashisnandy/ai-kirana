output "jwt_secret_id" {
  description = "Secret id of the JWT secret, for Cloud Run secret env vars."
  value       = google_secret_manager_secret.this["jwt-secret"].secret_id
}

output "agent_password_secret_id" {
  description = "Secret id of the agent password, for Agent Engine secret env vars."
  value       = google_secret_manager_secret.this["agent-password"].secret_id
}

output "jwt_version" {
  description = "Version name of the current JWT secret; a change rolls galla-api."
  value       = google_secret_manager_secret_version.jwt.name
}

output "agent_password_version" {
  description = "Version number of the agent password, e.g. 3. Using it orders the reader after the secret value and its access binding, and a rotation redeploys the reader."
  value       = google_secret_manager_secret_version.agent_password.version
  depends_on  = [google_secret_manager_secret_iam_member.agent_password]
}

output "agent_password_readers" {
  description = "Keys of the identities that may read the agent password, e.g. [\"agent\", \"api\"]."
  value       = toset(keys(var.agent_password_accessors))
}
