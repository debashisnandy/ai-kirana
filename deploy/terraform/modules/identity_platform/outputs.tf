output "api_key" {
  description = "Browser API key for the Firebase Auth SDK (VITE_FIREBASE_API_KEY). Public: it ships in every page and is restricted to identitytoolkit and the web hosts."
  value       = nonsensitive(google_apikeys_key.web.key_string)
}

output "auth_domain" {
  description = "Auth domain of the Firebase Auth SDK (VITE_FIREBASE_AUTH_DOMAIN), e.g. galla-demo-123.firebaseapp.com."
  value       = "${var.project_id}.firebaseapp.com"
}

output "google_sign_in_enabled" {
  description = "True when the Google provider is configured (google_oauth_client_id set)."
  value       = length(google_identity_platform_default_supported_idp_config.google) == 1
}
