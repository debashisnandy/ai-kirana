# Offline tests of the Cloud Deploy pipeline (Google provider mocked).

mock_provider "google" {}

variables {
  project_id             = "galla-demo-123"
  region                 = "asia-south1"
  cluster_id             = "projects/galla-demo-123/locations/asia-south1/clusters/galla"
  deploy_service_account = "galla-deploy@galla-demo-123.iam.gserviceaccount.com"
  build_service_account  = "galla-build@galla-demo-123.iam.gserviceaccount.com"
}

run "staging_then_approved_canary" {
  command = apply

  assert {
    condition     = google_clouddeploy_target.this["prod"].require_approval && !google_clouddeploy_target.this["staging"].require_approval
    error_message = "production needs approval (U10); staging does not"
  }
  assert {
    condition     = [for s in google_clouddeploy_delivery_pipeline.this.serial_pipeline[0].stages : s.target_id] == ["galla-staging", "galla-prod"]
    error_message = "staging first, then production"
  }
  assert {
    condition     = google_clouddeploy_delivery_pipeline.this.serial_pipeline[0].stages[1].strategy[0].canary[0].canary_deployment[0].percentages == tolist([25, 50]) && google_clouddeploy_delivery_pipeline.this.serial_pipeline[0].stages[1].strategy[0].canary[0].canary_deployment[0].verify
    error_message = "canary 25 % → 50 % → 100 % with verify"
  }
  assert {
    condition     = google_clouddeploy_delivery_pipeline.this.serial_pipeline[0].stages[1].strategy[0].canary[0].runtime_config[0].kubernetes[0].service_networking[0].service == "api-gateway"
    error_message = "the canary splits the api-gateway Service"
  }
  assert {
    condition     = alltrue([for t in google_clouddeploy_target.this : t.gke[0].dns_endpoint && t.execution_configs[0].service_account == "galla-deploy@galla-demo-123.iam.gserviceaccount.com"])
    error_message = "targets use the DNS endpoint and the deploy account"
  }
  assert {
    condition     = google_storage_bucket.artifacts.public_access_prevention == "enforced"
    error_message = "private artifact bucket"
  }
}

run "rejects_full_canary" {
  command = plan
  variables {
    canary_percentages = [100]
  }
  expect_failures = [var.canary_percentages]
}
