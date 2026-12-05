# Agent Engine (Vertex AI reasoning engine) running the Galla Assistant ADK agent (P3, ADR-026).
#
# Deployed from source, not from a pickled object: Agent Engine loads
# galla_agent.agent:root_agent and builds it from the environment at runtime. The password is a
# Secret Manager env var, so no secret is packaged with the agent (QA D-73).
#
# The source archive is an explicit allow-list of file names (var.agent_modules and
# requirements.txt). Nothing else from agent/ (.env, .venv, tests, eval) is uploaded, and a file
# that appears in galla_agent/ without being listed (for example a .py symlink to .env, QA D-116)
# stops the plan instead of being packed. A listed name that is a symlink (for example
# galla_agent/queries.py -> ../.env, QA D-116 residual) stops the plan too: Terraform's file
# functions follow links, so data.external asks the filesystem (find -type l) before the archive
# is written. Files are packed with mode 0644 (QA D-118), so the
# runtime can read them whatever user unpacks them.
#
# The archive is read at plan time: this module has no depends_on, so the data source is never
# deferred and filebase64() always reads the archive this plan wrote (QA D-99). The order after
# the password secret comes from var.password_secret_version instead.

locals {
  modules = [for m in var.agent_modules : "galla_agent/${m}"]
  found   = sort(fileset(var.agent_dir, "galla_agent/*.py"))
}

# Symbolic links among the files to pack (find -P never follows them). Runs locally at plan
# time; needs sh and find (any Linux or macOS shell).
data "external" "symlinks" {
  program = [
    "sh", "-c",
    "cd \"$1\" && links=$(find -P galla_agent requirements.txt -type l 2>/dev/null | LC_ALL=C tr -cd 'A-Za-z0-9_./\\n-' | tr '\\n' ' ') && printf '{\"links\":\"%s\"}' \"$links\"",
    "galla-symlinks", var.agent_dir,
  ]
}

data "archive_file" "source" {
  type             = "tar.gz"
  output_path      = var.archive_path
  output_file_mode = "0644"

  lifecycle {
    precondition {
      condition     = trimspace(data.external.symlinks.result.links) == ""
      error_message = "agent_dir has symbolic links among the files to pack (${trimspace(data.external.symlinks.result.links)}): replace them with regular files; a link could pack a file from outside the package (such as .env)."
    }
  }

  dynamic "source" {
    # Listed modules that exist (a missing one fails the precondition below, not a file read).
    for_each = concat([for m in local.modules : m if contains(local.found, m)], ["requirements.txt"])
    content {
      filename = source.value
      content  = file("${var.agent_dir}/${source.value}")
    }
  }
}

resource "google_vertex_ai_reasoning_engine" "agent" {
  project      = var.project_id
  region       = var.region
  display_name = var.display_name
  description  = "Galla Assistant: read-only answers about khata, demand and feedback (ADK)."

  spec {
    agent_framework = "google-adk"
    service_account = var.service_account_email

    source_code_spec {
      inline_source {
        # Read after the data source has written the archive (the reference orders it).
        source_archive = filebase64(data.archive_file.source.output_path)
      }
      python_spec {
        version           = var.python_version
        entrypoint_module = "galla_agent.agent"
        entrypoint_object = "root_agent"
        requirements_file = "requirements.txt"
      }
    }

    deployment_spec {
      dynamic "env" {
        for_each = var.env
        content {
          name  = env.key
          value = env.value
        }
      }
      secret_env {
        name = "GALLA_API_PASSWORD"
        secret_ref {
          secret  = var.password_secret_id
          version = var.password_secret_version
        }
      }
      min_instances = var.min_instances
      max_instances = var.max_instances
    }
  }

  lifecycle {
    precondition {
      condition     = contains(local.found, "galla_agent/agent.py") && contains(local.found, "galla_agent/__init__.py")
      error_message = "agent_dir must contain the galla_agent package (galla_agent/__init__.py and galla_agent/agent.py)."
    }
    precondition {
      condition     = local.found == sort(local.modules)
      error_message = "galla_agent/*.py differs from agent_modules: list new modules in agent_modules (a symlink or stray file is never packed)."
    }
  }
}
