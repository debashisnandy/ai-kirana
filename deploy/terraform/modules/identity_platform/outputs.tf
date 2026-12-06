output "api_key" {
  description = "Public Firebase Auth API key for the allowed browser hosts (VITE_FIREBASE_API_KEY)."
  value       = nonsensitive(google_apikeys_key.web.key_string)
}

output "native_api_key" {
  description = "Public Firebase Auth key for Expo native builds (EXPO_PUBLIC_FIREBASE_NATIVE_API_KEY), or null when judge sign-in is disabled."
  value       = var.judge_password_enabled ? nonsensitive(google_apikeys_key.native[0].key_string) : null
}

output "auth_domain" {
  description = "Auth domain of the Firebase Auth SDK (VITE_FIREBASE_AUTH_DOMAIN), e.g. galla-demo-123.firebaseapp.com."
  value       = "${var.project_id}.firebaseapp.com"
}

output "google_sign_in_enabled" {
  description = "True when the Google provider is configured (google_oauth_client_id set)."
  value       = length(google_identity_platform_default_supported_idp_config.google) == 1
}

output "authorized_domains" {
  description = "Hosts allowed to sign in (Cloud Run dashboard, GKE dashboards, localhost)."
  value       = var.authorized_domains
}
