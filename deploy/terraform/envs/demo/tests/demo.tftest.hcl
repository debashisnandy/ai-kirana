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
  agent_password = "demo-pass-1234-abcdefgh"
  agent_email    = "agent@example.test"
  shop_id        = "shop-test-1"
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

# --- v3 P9: Identity Platform, agent account, no default login ---

# Identity Platform is part of the base infra (the web build needs its key), with the web host,
# localhost and the auth domain allowed; no Google provider before the OAuth client exists.
run "identity_platform_in_base_infra" {
  command = apply

  assert {
    condition     = !output.google_sign_in_enabled
    error_message = "no Google provider without google_oauth_client_id"
  }
  assert {
    condition     = output.firebase_auth_domain == "galla-demo-123.firebaseapp.com"
    error_message = "auth domain is <project>.firebaseapp.com"
  }
  assert {
    condition     = output.firebase_api_key != null && output.firebase_api_key != ""
    error_message = "the web build gets the browser key"
  }
}

run "google_provider_with_client_id" {
  command = apply

  variables {
    google_oauth_client_id     = "1234-abc.apps.googleusercontent.com"
    google_oauth_client_secret = "test-client-secret"
  }

  assert {
    condition     = output.google_sign_in_enabled
    error_message = "the Google provider is created with the client id"
  }
}

# With a shop: galla-api gets the agent account (email, shop, password from the secret) and the
# identity project; galla-api may read the agent password secret.
run "api_gets_agent_account_with_shop" {
  command = plan

  variables {
    image_tag = "3f2c1ab"
  }

  assert {
    condition     = module.api[0].env_names == toset(["DATA_DIR", "GOOGLE_CLOUD_PROJECT", "GEMINI_LOCATION", "GEMINI_AUDIO_MODEL", "GEMINI_TEXT_MODEL", "IDENTITY_PROJECT_ID", "AGENT_EMAIL", "AGENT_SHOP_ID"])
    error_message = "galla-api env: identity project and agent email/shop"
  }
  assert {
    condition     = module.api[0].secret_env_names == toset(["JWT_SECRET", "AGENT_PASSWORD"])
    error_message = "AGENT_PASSWORD comes from Secret Manager"
  }
  assert {
    condition     = length(module.agent_engine) == 1
    error_message = "the agent is deployed when shop_id is set"
  }
  assert {
    condition     = module.secrets.agent_password_readers == toset(["agent", "api"])
    error_message = "galla-api may read the agent password (and only the agent and api may)"
  }
}

# Without a shop: no agent account in the API, no agent, no registration, no password access.
run "no_agent_without_shop" {
  command = plan

  variables {
    image_tag                = "3f2c1ab"
    shop_id                  = ""
    gemini_enterprise_app_id = "build-with-gemini_1796533046641"
  }

  assert {
    condition     = length(module.agent_engine) == 0 && length(module.gemini_enterprise) == 0
    error_message = "no Agent Engine or registration while shop_id is empty"
  }
  assert {
    condition     = length(setintersection(module.api[0].env_names, toset(["AGENT_EMAIL", "AGENT_SHOP_ID"]))) == 0 && !contains(module.api[0].secret_env_names, "AGENT_PASSWORD")
    error_message = "galla-api runs without an agent account (all three AGENT_* or none)"
  }
  assert {
    condition     = output.agent_engine == null && output.gemini_enterprise_registered == false && output.agent_email == ""
    error_message = "agent outputs are empty"
  }
  assert {
    condition     = module.secrets.agent_password_readers == toset(["agent"])
    error_message = "galla-api gets no access to the agent password without an agent account"
  }
}

run "rejects_password_under_20" {
  command = plan
  variables {
    agent_password = "nineteen-characters"
  }
  expect_failures = [var.agent_password]
}

run "api_gets_judge_identity_without_password" {
  command = plan

  variables {
    image_tag            = "3f2c1ab"
    shop_id              = ""
    judge_identity_uid   = "test-identity-uid"
    judge_identity_email = "judge@example.test"
  }

  assert {
    condition     = setintersection(module.api[0].env_names, toset(["JUDGE_IDENTITY_UID", "JUDGE_IDENTITY_EMAIL"])) == toset(["JUDGE_IDENTITY_UID", "JUDGE_IDENTITY_EMAIL"])
    error_message = "galla-api receives the judge UID and email"
  }
  assert {
    condition     = module.api[0].secret_env_names == toset(["JWT_SECRET"])
    error_message = "galla-api does not receive the judge's password"
  }
}

run "rejects_incomplete_judge_identity" {
  command = plan

  variables {
    judge_identity_uid = "test-identity-uid"
  }
  expect_failures = [var.judge_identity_email]
}

# P11: galla-api transcribes with gemini-3.5-flash by default. gemini-3.5-flash-lite romanized
# the real Hindi/Bengali clips (or wrote Bengali in Devanagari), which broke the native-script
# evidence (docs/accuracy.md).
run "api_transcribes_with_flash_by_default" {
  command = plan

  variables {
    image_tag = "3f2c1ab"
  }

  assert {
    condition     = var.gemini_audio_model == "gemini-3.5-flash" && contains(module.api[0].env_names, "GEMINI_AUDIO_MODEL")
    error_message = "the default transcription model must be gemini-3.5-flash (P11), passed to galla-api"
  }
}
