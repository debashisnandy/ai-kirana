# Unit tests of the Identity Platform module (terraform test, offline: Google provider mocked).

mock_provider "google" {
  mock_resource "google_apikeys_key" {
    defaults = {
      key_string = "AIzaTestKeyOnlyForTerraformTests000000"
    }
  }
}

variables {
  project_id         = "galla-demo-123"
  authorized_domains = ["localhost", "galla-web-123456789.asia-south1.run.app", "galla-demo-123.firebaseapp.com"]
  allowed_referrers  = ["https://galla-web-123456789.asia-south1.run.app/*", "http://localhost/*"]
}

# Before the OAuth client exists: config and key only, no Google provider.
run "config_without_client" {
  command = apply

  assert {
    condition     = google_identity_platform_config.this.authorized_domains == tolist(["localhost", "galla-web-123456789.asia-south1.run.app", "galla-demo-123.firebaseapp.com"])
    error_message = "authorized domains are passed through"
  }
  assert {
    condition     = length(google_identity_platform_default_supported_idp_config.google) == 0 && output.google_sign_in_enabled == false
    error_message = "no Google provider without a client id"
  }
  assert {
    condition     = output.auth_domain == "galla-demo-123.firebaseapp.com"
    error_message = "auth domain is <project>.firebaseapp.com"
  }
  assert {
    condition     = output.api_key == "AIzaTestKeyOnlyForTerraformTests000000"
    error_message = "the public browser key is an output"
  }
}

# With the client: the Google provider is created with the given id, enabled.
run "google_provider_with_client" {
  command = apply

  variables {
    google_oauth_client_id     = "1234-abc.apps.googleusercontent.com"
    google_oauth_client_secret = "test-client-secret"
  }

  assert {
    condition     = google_identity_platform_default_supported_idp_config.google[0].idp_id == "google.com" && google_identity_platform_default_supported_idp_config.google[0].client_id == "1234-abc.apps.googleusercontent.com" && google_identity_platform_default_supported_idp_config.google[0].enabled
    error_message = "google.com provider with the client id, enabled"
  }
  assert {
    condition     = output.google_sign_in_enabled
    error_message = "google_sign_in_enabled is true"
  }
}

# The browser key only works for Firebase Auth APIs and listed pages.
run "api_key_is_restricted" {
  command = plan

  assert {
    condition     = toset([for t in one(google_apikeys_key.web.restrictions).api_targets : t.service]) == toset(["identitytoolkit.googleapis.com", "securetoken.googleapis.com"])
    error_message = "the browser key is limited to sign-in and token refresh APIs"
  }
  assert {
    condition     = one(one(google_apikeys_key.web.restrictions).browser_key_restrictions).allowed_referrers == tolist(["https://galla-web-123456789.asia-south1.run.app/*", "http://localhost/*"])
    error_message = "the API key is limited to the web hosts"
  }
}

run "judge_sign_in_disabled_by_default" {
  command = plan

  assert {
    condition     = !one(one(google_identity_platform_config.this.sign_in).email).enabled && length(google_apikeys_key.native) == 0
    error_message = "no password provider or native API key by default"
  }
}

run "judge_sign_in_requires_password" {
  command = apply

  variables {
    judge_password_enabled     = true
    google_oauth_client_id     = "1234-abc.apps.googleusercontent.com"
    google_oauth_client_secret = "test-client-secret"
  }

  assert {
    condition     = one(one(google_identity_platform_config.this.sign_in).email).enabled && one(one(google_identity_platform_config.this.sign_in).email).password_required
    error_message = "the email provider accepts passwords and requires them"
  }
  assert {
    condition     = output.google_sign_in_enabled && output.native_api_key != null
    error_message = "Google sign-in stays enabled and native builds get a key"
  }
  assert {
    condition     = toset([for t in one(google_apikeys_key.native[0].restrictions).api_targets : t.service]) == toset(["identitytoolkit.googleapis.com", "securetoken.googleapis.com"])
    error_message = "the native key is limited to sign-in and token refresh APIs"
  }
  assert {
    condition     = length(one(google_apikeys_key.native[0].restrictions).browser_key_restrictions) == 0
    error_message = "the native key does not require a browser referrer"
  }
}

run "client_id_needs_secret" {
  command = plan
  variables {
    google_oauth_client_id = "1234-abc.apps.googleusercontent.com"
  }
  expect_failures = [google_identity_platform_default_supported_idp_config.google]
}

run "rejects_bad_client_id" {
  command = plan
  variables {
    google_oauth_client_id = "not-a-client"
  }
  expect_failures = [var.google_oauth_client_id]
}

run "rejects_domain_with_scheme" {
  command = plan
  variables {
    authorized_domains = ["https://galla-web.run.app"]
  }
  expect_failures = [var.authorized_domains]
}

run "rejects_wildcard_referrer" {
  command = plan
  variables {
    allowed_referrers = ["*"]
  }
  expect_failures = [var.allowed_referrers]
}
