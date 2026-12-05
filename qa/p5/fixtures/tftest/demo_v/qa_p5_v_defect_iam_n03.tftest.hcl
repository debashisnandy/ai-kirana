# P5 QA TFT-V defect run (scratch, instrumented copy of envs/demo).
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

# P5-IAM-N03 [D-95]: only galla-api has storage access (data bucket objectUser); no project-level storage role.
run "iam_n03_storage_principals" {
  command = apply
  variables {
    image_tag = "3f2c1ab"
  }
  assert {
    condition     = length([for k, m in output.qa_iam.qa_project_members : k if startswith(m.role, "roles/storage.")]) == 0
    error_message = "no project-level storage role (agent-storage, build-source exist today)"
  }
  assert {
    condition     = [for m in values(output.qa_storage.qa_members) : m.member] == ["serviceAccount:${module.iam.emails["api"]}"]
    error_message = "only the api SA on the data bucket"
  }
}
