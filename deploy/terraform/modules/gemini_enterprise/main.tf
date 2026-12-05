# Registers the Agent Engine agent in an existing Gemini Enterprise app (ADR-026, P9).
#
# The Google provider has no resource for agent registration, so this wraps the tested P3 script
# agent/deploy/register_gemini_enterprise.py (Discovery Engine v1alpha agents API) in
# terraform_data + local-exec. The app itself needs Gemini Enterprise licences, so it is created
# once in the console and passed in as app_id. With app_id empty nothing is registered.
#
# Runs on the machine that applies Terraform: needs python with httpx, and gcloud logged in.
# Values reach the script through environment variables, never through the shell command text.
# Registration runs again only when the engine, app, location or display name change.
# terraform destroy does not remove the registration (delete it in the Gemini Enterprise console).

resource "terraform_data" "registration" {
  count = var.app_id == "" ? 0 : 1

  triggers_replace = {
    project          = var.project_id
    location         = var.location
    app_id           = var.app_id
    reasoning_engine = var.reasoning_engine
    display_name     = var.display_name
  }

  provisioner "local-exec" {
    working_dir = var.agent_dir
    command     = "\"$GE_PYTHON\" deploy/register_gemini_enterprise.py --project \"$GE_PROJECT\" --location \"$GE_LOCATION\" --app-id \"$GE_APP_ID\" --reasoning-engine \"$GE_ENGINE\" --display-name \"$GE_DISPLAY_NAME\""
    environment = {
      GE_PYTHON       = var.python
      GE_PROJECT      = var.project_id
      GE_LOCATION     = var.location
      GE_APP_ID       = var.app_id
      GE_ENGINE       = var.reasoning_engine
      GE_DISPLAY_NAME = var.display_name
    }
  }
}
