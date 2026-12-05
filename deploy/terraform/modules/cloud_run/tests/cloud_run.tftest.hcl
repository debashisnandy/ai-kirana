# Unit tests of one Cloud Run service (offline, Google provider mocked).

mock_provider "google" {}

variables {
  project_id            = "galla-demo-123"
  region                = "asia-south1"
  name                  = "galla-api"
  image                 = "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-api:3f2c1ab"
  port                  = 8080
  service_account_email = "galla-api@galla-demo-123.iam.gserviceaccount.com"
}

# galla-api shape: bucket mounted at /app/data, gen2, single instance, secret from Secret Manager.
run "api_with_data_bucket" {
  command = plan

  variables {
    max_instances = 1
    data_bucket   = "galla-demo-123-galla-data"
    env           = { GEMINI_LOCATION = "asia-south1" }
    secret_env    = { JWT_SECRET = { secret = "galla-jwt-secret" } }
  }

  assert {
    condition     = google_cloud_run_v2_service.this.template[0].execution_environment == "EXECUTION_ENVIRONMENT_GEN2"
    error_message = "a Cloud Storage volume needs gen2"
  }
  assert {
    condition     = google_cloud_run_v2_service.this.template[0].scaling[0].max_instance_count == 1
    error_message = "galla-api must have one instance at most"
  }
  assert {
    condition     = google_cloud_run_v2_service.this.template[0].volumes[0].gcs[0].bucket == "galla-demo-123-galla-data" && google_cloud_run_v2_service.this.template[0].volumes[0].gcs[0].read_only == false
    error_message = "the data bucket is mounted read-write"
  }
  assert {
    condition     = google_cloud_run_v2_service.this.template[0].containers[0].volume_mounts[0].mount_path == "/app/data"
    error_message = "mounted at /app/data (WORKDIR /app + DATA_DIR=data)"
  }
  assert {
    condition     = contains(google_cloud_run_v2_service.this.template[0].volumes[0].gcs[0].mount_options, "uid=10001")
    error_message = "files must belong to the non-root app user (uid 10001)"
  }
  assert {
    condition     = [for e in google_cloud_run_v2_service.this.template[0].containers[0].env : e.value_source[0].secret_key_ref[0].secret if e.name == "JWT_SECRET"] == ["galla-jwt-secret"]
    error_message = "JWT_SECRET comes from Secret Manager"
  }
  assert {
    condition     = alltrue([for e in google_cloud_run_v2_service.this.template[0].containers[0].env : e.value == null || e.value == "" if e.name == "JWT_SECRET"])
    error_message = "JWT_SECRET is never a plain value"
  }
  assert {
    condition     = google_cloud_run_v2_service.this.invoker_iam_disabled == true && google_cloud_run_v2_service.this.deletion_protection == false
    error_message = "demo default: public by URL, deletable by cloud-down"
  }
  assert {
    condition     = google_cloud_run_v2_service.this.template[0].containers[0].startup_probe[0].http_get[0].path == "/healthz"
    error_message = "traffic waits for /healthz"
  }
}

# galla-web shape: no volume, default execution environment.
run "web_without_volume" {
  command = plan

  variables {
    name          = "galla-web"
    image         = "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-web:3f2c1ab"
    port          = 5173
    max_instances = 2
  }

  assert {
    condition     = length(google_cloud_run_v2_service.this.template[0].volumes) == 0 && google_cloud_run_v2_service.this.template[0].execution_environment == null
    error_message = "no volume and no gen2 requirement without a bucket"
  }
}

# A mounted file store with two writers would corrupt store.json.
run "bucket_requires_single_instance" {
  command = plan
  variables {
    max_instances = 2
    data_bucket   = "galla-demo-123-galla-data"
  }
  expect_failures = [google_cloud_run_v2_service.this]
}

run "rejects_image_without_tag" {
  command = plan
  variables {
    image = "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-api"
  }
  expect_failures = [var.image]
}

run "rejects_bad_name" {
  command = plan
  variables {
    name = "Galla_API"
  }
  expect_failures = [var.name]
}

run "rejects_port_zero" {
  command = plan
  variables {
    port = 0
  }
  expect_failures = [var.port]
}
