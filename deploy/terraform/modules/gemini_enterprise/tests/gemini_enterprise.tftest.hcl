# Unit tests of the registration wrapper (plan only: apply would call the real API).

variables {
  project_id       = "galla-demo-123"
  reasoning_engine = "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"
  agent_dir        = "../../../../agent"
}

run "skipped_without_app_id" {
  command = plan
  assert {
    condition     = length(terraform_data.registration) == 0 && output.registered == false
    error_message = "nothing is registered without an app id"
  }
}

run "planned_with_app_id" {
  command = plan
  variables {
    app_id = "galla-app_1733400000"
  }
  assert {
    condition     = length(terraform_data.registration) == 1 && terraform_data.registration[0].triggers_replace.reasoning_engine == "projects/galla-demo-123/locations/asia-south1/reasoningEngines/123"
    error_message = "registration planned for the given engine"
  }
}

run "rejects_shell_metacharacters_in_app_id" {
  command = plan
  variables {
    app_id = "x; rm -rf /"
  }
  expect_failures = [var.app_id]
}

run "rejects_regional_location" {
  command = plan
  variables {
    location = "asia-south1"
  }
  expect_failures = [var.location]
}

run "rejects_bad_engine_name" {
  command = plan
  variables {
    reasoning_engine = "projects/p/locations/l/reasoningEngines/abc"
  }
  expect_failures = [var.reasoning_engine]
}
