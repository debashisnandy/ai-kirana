# Unit tests of the demo environment wiring (terraform test, offline: Google provider mocked).
# Run: terraform -chdir=deploy/terraform/envs/demo init -backend=false && terraform -chdir=... test

mock_provider "google" {
  mock_resource "google_cloud_run_v2_service" {
    defaults = {
      uri = "https://galla-svc-123456789.asia-south1.run.app"
    }
  }
  mock_resource "google_vertex_ai_reasoning_engine" {
    defaults = {
      name = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"
    }
  }
  mock_resource "google_service_account" {
    defaults = {
      email = "sa@galla-demo-123.iam.gserviceaccount.com"
      id    = "projects/galla-demo-123/serviceAccounts/sa@galla-demo-123.iam.gserviceaccount.com"
    }
  }
}

variables {
  project_id     = "galla-demo-123"
  agent_password = "demo-pass-1234"
}

# Step 2 of cloud-up: without an image tag no service, agent or registration is created.
run "base_infra_without_image_tag" {
  command = apply

  assert {
    condition     = length(module.api) == 0 && length(module.web) == 0 && length(module.agent_engine) == 0 && length(module.gemini_enterprise) == 0
    error_message = "no service may be planned without image_tag"
  }
  assert {
    condition     = output.api_url == null && output.web_url == null && output.agent_engine == null
    error_message = "service outputs must be null before the first deploy"
  }
  assert {
    condition     = output.data_bucket == "galla-demo-123-galla-data"
    error_message = "default data bucket name is <project>-galla-data"
  }
  assert {
    condition     = output.repository_url == "asia-south1-docker.pkg.dev/galla-demo-123/galla"
    error_message = "images live in the Mumbai repository galla"
  }
}

# Step 4: with a tag, both services and the agent are deployed; no registration without an app id.
run "full_deploy_without_app_id" {
  command = apply

  variables {
    image_tag = "3f2c1ab"
  }

  assert {
    condition     = length(module.api) == 1 && length(module.web) == 1 && length(module.agent_engine) == 1
    error_message = "api, web and agent must be deployed with an image tag"
  }
  assert {
    condition     = output.gemini_enterprise_registered == false
    error_message = "no registration without gemini_enterprise_app_id"
  }
  assert {
    condition     = output.agent_engine == "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"
    error_message = "agent_engine output is the reasoning engine name"
  }
}

# With an app id the registration is planned (plan only: apply would call the real API).
run "registration_with_app_id" {
  command = plan

  variables {
    image_tag                = "3f2c1ab"
    gemini_enterprise_app_id = "galla-app_1733400000"
  }

  assert {
    condition     = length(module.gemini_enterprise) == 1
    error_message = "registration module must be planned"
  }
}

run "custom_bucket_name" {
  command = plan

  variables {
    data_bucket_name = "my-galla-data"
  }

  assert {
    condition     = output.data_bucket == "my-galla-data"
    error_message = "data_bucket_name overrides the default"
  }
}

run "rejects_latest_tag" {
  command = plan
  variables {
    image_tag = "latest"
  }
  expect_failures = [var.image_tag]
}

run "rejects_global_gemini_location" {
  command = plan
  variables {
    gemini_location = "global"
  }
  expect_failures = [var.gemini_location]
}

run "rejects_bad_project_id" {
  command = plan
  variables {
    project_id = "Galla_Demo"
  }
  expect_failures = [var.project_id]
}

run "rejects_bad_shop_id" {
  command = plan
  variables {
    shop_id = "../shop"
  }
  expect_failures = [var.shop_id]
}

run "rejects_short_agent_password" {
  command = plan
  variables {
    agent_password = "short"
  }
  expect_failures = [var.agent_password]
}
