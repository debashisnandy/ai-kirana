# Cloud SQL for PostgreSQL 16 of the GKE track (execution-plan P16, ADR-021).
#
#   * Private IP only (no public IP), IAM database authentication on. Services connect through
#     the Cloud SQL Auth Proxy sidecar as their own IAM user; no service has a password.
#   * One instance, two databases: galla (production) and galla_staging.
#   * Backups with point-in-time recovery; deletion protection on both in Terraform and in the API.
#   * Zonal (cost). Regional high availability is backlog (execution-plan §7 7a).
#   * galla_migrator: the one built-in user, for schema migrations (backend cmd/migrate). Its
#     password is generated here and kept in Secret Manager, readable only by the migrate account.
#     It owns the schema and grants the service roles to the IAM users.

resource "google_sql_database_instance" "this" {
  project             = var.project_id
  name                = var.name
  region              = var.region
  database_version    = "POSTGRES_16"
  deletion_protection = var.deletion_protection

  settings {
    tier                        = var.tier
    edition                     = "ENTERPRISE"
    availability_type           = "ZONAL"
    deletion_protection_enabled = var.deletion_protection

    ip_configuration {
      ipv4_enabled    = false
      private_network = var.network_id
      ssl_mode        = "ENCRYPTED_ONLY"
    }

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "20:30" # 02:00 IST
      transaction_log_retention_days = 7
      backup_retention_settings {
        retained_backups = 7
      }
    }

    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }

    insights_config {
      query_insights_enabled  = true
      record_application_tags = false
      record_client_address   = false
    }
  }

  # The private IP needs the Private Service Access peering first.
  depends_on = [terraform_data.psa]
}

# Carries the dependency on the network module's peering (module outputs cannot be depends_on).
resource "terraform_data" "psa" {
  input = var.psa_connection
}

resource "google_sql_database" "this" {
  for_each = toset(var.databases)

  project  = var.project_id
  instance = google_sql_database_instance.this.name
  name     = each.key
}

# One IAM database user per service account (the name drops ".gserviceaccount.com").
resource "google_sql_user" "iam" {
  for_each = var.iam_users

  project  = var.project_id
  instance = google_sql_database_instance.this.name
  name     = trimsuffix(each.value, ".gserviceaccount.com")
  type     = "CLOUD_IAM_SERVICE_ACCOUNT"
}

resource "random_password" "migrator" {
  length  = 40
  special = false
}

resource "google_sql_user" "migrator" {
  project  = var.project_id
  instance = google_sql_database_instance.this.name
  name     = "galla_migrator"
  password = random_password.migrator.result
}

resource "google_secret_manager_secret" "migrator" {
  project   = var.project_id
  secret_id = "${var.prefix}-db-migrator-password"

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }
}

resource "google_secret_manager_secret_version" "migrator" {
  secret      = google_secret_manager_secret.migrator.id
  secret_data = random_password.migrator.result
}

resource "google_secret_manager_secret_iam_member" "migrator" {
  project   = var.project_id
  secret_id = google_secret_manager_secret.migrator.secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${var.migrator_reader}"
}
