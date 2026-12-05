# Unit tests of the Agent Engine deployment (offline, Google provider mocked; archive real).

mock_provider "google" {}

variables {
  project_id            = "galla-demo-123"
  region                = "asia-south1"
  agent_dir             = "../../../../agent"
  archive_path          = ".build/test-agent-source.tar.gz"
  service_account_email = "galla-agent@galla-demo-123.iam.gserviceaccount.com"
  password_secret_id    = "galla-agent-password"
  env = {
    GALLA_API_URL     = "https://galla-api-123456789.asia-south1.run.app"
    GALLA_API_EMAIL   = "owner@mondal.store"
    GALLA_SHOP_ID     = "shop-1"
    GALLA_AGENT_MODEL = "gemini-3.5-flash"
  }
}

run "source_deploy" {
  command = plan

  assert {
    condition     = toset([for s in data.archive_file.source.source : s.filename]) == toset(["galla_agent/__init__.py", "galla_agent/agent.py", "galla_agent/client.py", "galla_agent/config.py", "galla_agent/queries.py", "galla_agent/tools.py", "requirements.txt"])
    error_message = "the archive holds only galla_agent/*.py and requirements.txt (no .env, tests, venv)"
  }
  assert {
    condition     = google_vertex_ai_reasoning_engine.agent.spec[0].source_code_spec[0].python_spec[0].entrypoint_module == "galla_agent.agent" && google_vertex_ai_reasoning_engine.agent.spec[0].source_code_spec[0].python_spec[0].entrypoint_object == "root_agent"
    error_message = "Agent Engine loads galla_agent.agent:root_agent"
  }
  assert {
    condition     = one(google_vertex_ai_reasoning_engine.agent.spec[0].deployment_spec[0].secret_env).name == "GALLA_API_PASSWORD" && one(google_vertex_ai_reasoning_engine.agent.spec[0].deployment_spec[0].secret_env).secret_ref[0].secret == "galla-agent-password"
    error_message = "the password comes from Secret Manager"
  }
  assert {
    condition     = !contains([for e in google_vertex_ai_reasoning_engine.agent.spec[0].deployment_spec[0].env : e.name], "GALLA_API_PASSWORD")
    error_message = "the password is never a plain env var"
  }
  assert {
    condition     = google_vertex_ai_reasoning_engine.agent.spec[0].service_account == "galla-agent@galla-demo-123.iam.gserviceaccount.com"
    error_message = "runs as the agent service account"
  }
}

run "rejects_http_api_url" {
  command = plan
  variables {
    env = { GALLA_API_URL = "http://galla-api.run.app", GALLA_API_EMAIL = "a@b", GALLA_SHOP_ID = "shop-1" }
  }
  expect_failures = [var.env]
}

run "rejects_api_url_with_path" {
  command = plan
  variables {
    env = { GALLA_API_URL = "https://galla-api.run.app/graphql", GALLA_API_EMAIL = "a@b", GALLA_SHOP_ID = "shop-1" }
  }
  expect_failures = [var.env]
}

run "rejects_plain_password_env" {
  command = plan
  variables {
    env = { GALLA_API_URL = "https://galla-api.run.app", GALLA_API_EMAIL = "a@b", GALLA_SHOP_ID = "shop-1", GALLA_API_PASSWORD = "x" }
  }
  expect_failures = [var.env]
}

run "rejects_missing_shop" {
  command = plan
  variables {
    env = { GALLA_API_URL = "https://galla-api.run.app", GALLA_API_EMAIL = "a@b" }
  }
  expect_failures = [var.env]
}
