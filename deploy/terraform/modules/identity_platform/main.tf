# Identity Platform for Google and the prototype judge's password sign-in on the dashboard and
# mobile. The backend verifies ID tokens and authorizes the configured judge UID.
#
#   - the project's Identity Platform config, with the domains allowed to run sign-in;
#   - the Google provider (google.com) with the OAuth web client of execution-plan §5 U4
#     (skipped while google_oauth_client_id is empty, so the base infra can come first);
#   - public Firebase Auth API keys. The browser key also restricts the allowed web hosts.
#
# The OAuth client secret is a sensitive input (TF_VAR_google_oauth_client_secret) and ends up in
# the Terraform state like the other secrets: the state bucket must stay private (bootstrap).

resource "google_identity_platform_config" "this" {
  project            = var.project_id
  authorized_domains = var.authorized_domains

  sign_in {
    allow_duplicate_emails = false

    email {
      enabled           = var.judge_password_enabled
      password_required = var.judge_password_enabled
    }
  }
}

resource "google_identity_platform_default_supported_idp_config" "google" {
  count = var.google_oauth_client_id != "" ? 1 : 0

  project       = var.project_id
  idp_id        = "google.com"
  client_id     = var.google_oauth_client_id
  client_secret = var.google_oauth_client_secret
  enabled       = true

  lifecycle {
    precondition {
      condition     = var.google_oauth_client_secret != ""
      error_message = "google_oauth_client_secret is required with google_oauth_client_id (export TF_VAR_google_oauth_client_secret)."
    }
  }

  depends_on = [google_identity_platform_config.this]
}

resource "google_apikeys_key" "web" {
  project      = var.project_id
  name         = var.api_key_name
  display_name = "Galla web sign-in (Identity Platform)"

  restrictions {
    api_targets {
      service = "identitytoolkit.googleapis.com"
    }
    api_targets {
      service = "securetoken.googleapis.com"
    }
    browser_key_restrictions {
      allowed_referrers = var.allowed_referrers
    }
  }
}

# Expo's Firebase JS SDK does not send a browser referrer in native builds.
resource "google_apikeys_key" "native" {
  count = var.judge_password_enabled ? 1 : 0

  project      = var.project_id
  name         = "galla-native-identity"
  display_name = "Galla native sign-in (Identity Platform)"

  restrictions {
    api_targets {
      service = "identitytoolkit.googleapis.com"
    }
    api_targets {
      service = "securetoken.googleapis.com"
    }
  }
}
