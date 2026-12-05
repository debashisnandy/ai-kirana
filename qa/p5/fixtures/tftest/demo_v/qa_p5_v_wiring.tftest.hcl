# P5 QA TFT-V (scratch, instrumented copy of envs/demo): wiring inside child modules.
mock_provider "google" {
  # R1: service accounts get generated, distinct email/id values (no defaults).
  mock_resource "google_cloud_run_v2_service" {
    defaults = { uri = "https://galla-api-123456789.asia-south1.run.app" }
  }
  mock_resource "google_vertex_ai_reasoning_engine" {
    defaults = { name = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123" }
  }
}

variables {
  project_id     = "galla-demo-123"
  agent_password = "QA-P5-Needle-pw-7f3a9c"
}

# P5-ENV-D03: galla-api wiring (R1: SA compared with module.iam.emails, all distinct).
run "env_d03_api" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = length(toset(values(module.iam.emails))) == 4
    error_message = "R1 sanity: the 4 SA emails are pairwise different"
  }
  assert {
    condition     = output.qa_api[0].qa_service.name == "galla-api" && output.qa_api[0].qa_service.template[0].containers[0].image == "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-api:3f2c1ab"
    error_message = "name and image"
  }
  assert {
    condition     = output.qa_api[0].qa_service.template[0].containers[0].ports[0].container_port == 8080 && output.qa_api[0].qa_service.template[0].scaling[0].max_instance_count == 1 && output.qa_api[0].qa_service.template[0].execution_environment == "EXECUTION_ENVIRONMENT_GEN2"
    error_message = "port, max 1, gen2"
  }
  assert {
    condition     = output.qa_api[0].qa_service.template[0].volumes[0].gcs[0].bucket == "galla-demo-123-galla-data" && output.qa_api[0].qa_service.template[0].containers[0].volume_mounts[0].mount_path == "/app/data"
    error_message = "data bucket at /app/data"
  }
  assert {
    condition     = output.qa_api[0].qa_service.template[0].service_account == module.iam.emails["api"]
    error_message = "runs as the api SA"
  }
  assert {
    condition     = { for e in output.qa_api[0].qa_service.template[0].containers[0].env : e.name => e.value if length(e.value_source) == 0 } == { DATA_DIR = "data", GOOGLE_CLOUD_PROJECT = "galla-demo-123", GEMINI_LOCATION = "asia-south1", GEMINI_AUDIO_MODEL = "gemini-3.5-flash-lite", GEMINI_TEXT_MODEL = "gemini-3.5-flash" }
    error_message = "plain env exactly the 5 settings (no PORT, GEMINI_ENDPOINT, GEMINI_STATIC_TOKEN, GEMINI_API_KEY, JWT_SECRET)"
  }
  assert {
    condition     = [for e in output.qa_api[0].qa_service.template[0].containers[0].env : [e.name, e.value_source[0].secret_key_ref[0].secret, e.value_source[0].secret_key_ref[0].version] if length(e.value_source) > 0] == [["JWT_SECRET", "galla-jwt-secret", "latest"]]
    error_message = "JWT_SECRET from Secret Manager, latest"
  }
}

# P5-ENV-D04: galla-web wiring.
run "env_d04_web" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = output.qa_web[0].qa_service.name == "galla-web" && output.qa_web[0].qa_service.template[0].containers[0].image == "asia-south1-docker.pkg.dev/galla-demo-123/galla/galla-web:3f2c1ab" && output.qa_web[0].qa_service.template[0].containers[0].ports[0].container_port == 5173
    error_message = "name, image, port"
  }
  assert {
    condition     = output.qa_web[0].qa_service.template[0].scaling[0].max_instance_count == 2 && output.qa_web[0].qa_service.template[0].containers[0].resources[0].limits.memory == "256Mi" && length(output.qa_web[0].qa_service.template[0].volumes) == 0
    error_message = "max 2, 256Mi, no volume"
  }
  assert {
    condition     = output.qa_web[0].qa_service.template[0].service_account == module.iam.emails["web"] && module.iam.emails["web"] != module.iam.emails["api"]
    error_message = "runs as the web SA"
  }
  assert {
    condition     = length(output.qa_web[0].qa_service.template[0].containers[0].env) == 0
    error_message = "no env, no secret env"
  }
}

# P5-ENV-D05: Agent Engine wiring; the web URL differs, so a web/api swap would fail.
run "env_d05_agent" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  override_module {
    target  = module.web
    outputs = { uri = "https://galla-web-999.asia-south1.run.app", name = "galla-web" }
  }
  assert {
    condition     = { for e in output.qa_ae[0].qa_engine.spec[0].deployment_spec[0].env : e.name => e.value } == { GALLA_API_URL = output.api_url, GALLA_API_EMAIL = "owner@mondal.store", GALLA_SHOP_ID = "shop-1", GALLA_AGENT_MODEL = "gemini-3.5-flash" } && output.api_url != output.web_url
    error_message = "agent env (GALLA_API_URL is the api URL, not the web URL)"
  }
  assert {
    condition     = one(output.qa_ae[0].qa_engine.spec[0].deployment_spec[0].secret_env).name == "GALLA_API_PASSWORD" && one(output.qa_ae[0].qa_engine.spec[0].deployment_spec[0].secret_env).secret_ref[0].secret == "galla-agent-password"
    error_message = "password from Secret Manager"
  }
  assert {
    condition     = output.qa_ae[0].qa_engine.region == "asia-south1" && output.qa_ae[0].qa_engine.spec[0].service_account == module.iam.emails["agent"]
    error_message = "region and agent SA"
  }
}

# P5-ENV-D06: Agent Engine region override; everything else stays in Mumbai (no error).
run "env_d06_agent_region" {
  command = apply
  variables {
    image_tag           = "3f2c1ab"
    agent_engine_region = "asia-south2"
  }
  # Fix round: an Indian non-Mumbai agent region gives the ADR-002 agent-region warning (allowed
  # by the plan: "warning optional"); terraform test reports a failed check as an error unless
  # it is expected.
  expect_failures = [check.adr_002_agent_region]
  assert {
    condition     = output.qa_ae[0].qa_engine.region == "asia-south2" && output.qa_api[0].qa_service.location == "asia-south1" && output.qa_web[0].qa_service.location == "asia-south1" && output.qa_storage.qa_bucket.location == "asia-south1"
    error_message = "engine in asia-south2, rest in asia-south1"
  }
}

# P5-ENV-D07: registration planned with the expected triggers (plan only, R13).
run "env_d07_registration_plan" {
  command = plan
  variables {
    image_tag                = "3f2c1ab"
    gemini_enterprise_app_id = "galla-app_1733400000"
  }
  assert {
    condition     = length(output.qa_ge[0].qa_registration) == 1 && output.qa_ge[0].qa_registration[0].triggers_replace.project == "galla-demo-123" && output.qa_ge[0].qa_registration[0].triggers_replace.location == "global" && output.qa_ge[0].qa_registration[0].triggers_replace.app_id == "galla-app_1733400000" && output.qa_ge[0].qa_registration[0].triggers_replace.display_name == "Galla Assistant"
    error_message = "registration triggers"
  }
}

# P5-ENV-D08: data bucket default name, kept on destroy by default.
run "env_d08_bucket_default" {
  command = plan
  assert {
    condition     = output.qa_storage.qa_bucket.name == "galla-demo-123-galla-data" && output.qa_storage.qa_bucket.force_destroy == false
    error_message = "default bucket, not force-destroyed"
  }
}

# P5-ENV-D08: custom name; force_destroy only with allow_data_loss.
run "env_d08_bucket_custom" {
  command = plan
  variables {
    data_bucket_name = "my-galla-data"
    allow_data_loss  = true
  }
  assert {
    condition     = output.qa_storage.qa_bucket.name == "my-galla-data" && output.qa_storage.qa_bucket.force_destroy == true
    error_message = "custom bucket, force_destroy with allow_data_loss"
  }
}

# P5-IAM-N04: no public principal anywhere.
run "iam_n04_no_public" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = !strcontains(jsonencode([output.qa_api, output.qa_web, output.qa_ae, output.qa_storage, output.qa_secrets, output.qa_iam, output.qa_ar]), "allUsers") && !strcontains(jsonencode([output.qa_api, output.qa_web, output.qa_ae, output.qa_storage, output.qa_secrets, output.qa_iam, output.qa_ar]), "allAuthenticatedUsers")
    error_message = "no allUsers / allAuthenticatedUsers"
  }
}

# P5-IAM-N05: each secret readable only by its workload.
run "iam_n05_secret_access" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = [for m in values(output.qa_secrets.qa_jwt_members) : m.member] == ["serviceAccount:${module.iam.emails["api"]}"] && [for m in values(output.qa_secrets.qa_password_members) : m.member] == ["serviceAccount:${module.iam.emails["agent"]}"]
    error_message = "jwt -> api only, password -> agent only"
  }
  assert {
    condition     = length(toset(values(module.iam.emails))) == 4
    error_message = "R1 sanity"
  }
}

# P5-RES-D01: every location is asia-south1 (no-warning part: harness, C-1).
run "res_d01_locations" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = alltrue([output.qa_api[0].qa_service.location == "asia-south1", output.qa_web[0].qa_service.location == "asia-south1", output.qa_storage.qa_bucket.location == "asia-south1", output.qa_ar.qa_repo.location == "asia-south1", output.qa_ae[0].qa_engine.region == "asia-south1"])
    error_message = "services, bucket, repository, engine in Mumbai"
  }
  assert {
    condition     = alltrue([for s in values(output.qa_secrets.qa_secrets) : [for r in s.replication[0].user_managed[0].replicas : r.location] == ["asia-south1"]])
    error_message = "secret replicas in Mumbai"
  }
  assert {
    condition     = one([for e in output.qa_api[0].qa_service.template[0].containers[0].env : e.value if e.name == "GEMINI_LOCATION"]) == "asia-south1"
    error_message = "Gemini in Mumbai"
  }
}
