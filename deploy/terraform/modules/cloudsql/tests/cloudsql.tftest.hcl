# Offline tests of Cloud SQL (Google provider mocked; random real).

mock_provider "google" {}

variables {
  project_id      = "galla-demo-123"
  region          = "asia-south1"
  network_id      = "projects/galla-demo-123/global/networks/galla-vpc"
  psa_connection  = "galla-vpc:servicenetworking.googleapis.com"
  iam_users       = { record = "galla-record@galla-demo-123.iam.gserviceaccount.com", gateway = "galla-gw@galla-demo-123.iam.gserviceaccount.com" }
  migrator_reader = "galla-migrate@galla-demo-123.iam.gserviceaccount.com"
}

run "private_iam_protected" {
  command = apply

  assert {
    condition     = google_sql_database_instance.this.database_version == "POSTGRES_16" && google_sql_database_instance.this.region == "asia-south1"
    error_message = "PostgreSQL 16 in Mumbai"
  }
  assert {
    condition     = google_sql_database_instance.this.settings[0].ip_configuration[0].ipv4_enabled == false && google_sql_database_instance.this.settings[0].ip_configuration[0].private_network != ""
    error_message = "private IP only"
  }
  assert {
    condition     = anytrue([for f in google_sql_database_instance.this.settings[0].database_flags : f.name == "cloudsql.iam_authentication" && f.value == "on"])
    error_message = "IAM database authentication on"
  }
  assert {
    condition     = google_sql_database_instance.this.deletion_protection && google_sql_database_instance.this.settings[0].deletion_protection_enabled
    error_message = "deletion protection in Terraform and in the API"
  }
  assert {
    condition     = google_sql_database_instance.this.settings[0].backup_configuration[0].enabled && google_sql_database_instance.this.settings[0].backup_configuration[0].point_in_time_recovery_enabled
    error_message = "backups with point-in-time recovery"
  }
  assert {
    condition     = toset(keys(google_sql_database.this)) == toset(["galla", "galla_staging"])
    error_message = "production and staging databases"
  }
  assert {
    condition     = google_sql_user.iam["record"].name == "galla-record@galla-demo-123.iam" && google_sql_user.iam["record"].type == "CLOUD_IAM_SERVICE_ACCOUNT"
    error_message = "IAM users named without .gserviceaccount.com"
  }
  assert {
    condition     = google_secret_manager_secret_iam_member.migrator.member == "serviceAccount:galla-migrate@galla-demo-123.iam.gserviceaccount.com"
    error_message = "only the migrate account reads the migrator password"
  }
  assert {
    condition     = length(random_password.migrator.result) == 40
    error_message = "generated migrator password"
  }
}
