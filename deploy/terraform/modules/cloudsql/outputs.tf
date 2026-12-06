output "connection_name" {
  description = "Instance connection name (P:R:NAME) for the Cloud SQL Auth Proxy."
  value       = google_sql_database_instance.this.connection_name
}

output "private_ip" {
  description = "Private IP of the instance."
  value       = google_sql_database_instance.this.private_ip_address
}

output "iam_user_names" {
  description = "Database user names of the IAM users, by key (what DB_IAM_USER is set to)."
  value       = { for k, u in google_sql_user.iam : k => u.name }
}

output "migrator_secret_id" {
  description = "Secret id of the migrator password."
  value       = google_secret_manager_secret.migrator.secret_id
}
