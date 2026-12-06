output "api_url" {
  description = "galla-api URL (smoke.sh, mobile app GALLA_API_URL); null before the first image deploy."
  value       = local.deploy ? module.api[0].uri : null
}

output "web_url" {
  description = "galla-web URL (owner dashboard); null before the first image deploy."
  value       = local.deploy ? module.web[0].uri : null
}

output "agent_engine" {
  description = "Agent Engine resource name of the Galla Assistant; null before the first image deploy or while shop_id is empty."
  value       = local.deploy_agent ? module.agent_engine[0].name : null
}

output "repository_url" {
  description = "Image path prefix for cloudbuild.yaml."
  value       = module.artifact_registry.repository_url
}

output "repository_id" {
  description = "Artifact Registry repository id (cloudbuild _REPO)."
  value       = module.artifact_registry.repository_id
}

output "build_service_account" {
  description = "Service account resource id for gcloud builds submit --service-account."
  value       = module.iam.ids["build"]
}

output "data_bucket" {
  description = "Data bucket of galla-api."
  value       = module.storage.bucket_name
}

output "gemini_enterprise_registered" {
  description = "True when the agent registration in Gemini Enterprise ran (app id set)."
  value       = local.deploy_agent ? module.gemini_enterprise[0].registered : false
}

output "api_urls" {
  description = "Every URL of galla-api (Cloud Run lists the deterministic URL used by the web build); empty before the first image deploy."
  value       = local.deploy ? module.api[0].urls : []
}

output "build_source_bucket" {
  description = "Bucket for gcloud builds submit --gcs-source-staging-dir (read only by the build account)."
  value       = module.artifact_registry.source_bucket
}

output "agent_email" {
  description = "Login of the agent (and of the cloud smoke test); empty while shop_id is empty (no agent account)."
  value       = local.agent ? var.agent_email : ""
}

output "shop_id" {
  description = "Shop the agent answers for (and that the cloud smoke test reads); empty: no agent yet."
  value       = var.shop_id
}

output "firebase_api_key" {
  description = "Public browser key of the sign-in SDK (web build VITE_FIREBASE_API_KEY)."
  value       = module.identity_platform.api_key
}

output "firebase_native_api_key" {
  description = "Public native Firebase Auth key (EXPO_PUBLIC_FIREBASE_NATIVE_API_KEY), or null when judge sign-in is disabled."
  value       = module.identity_platform.native_api_key
}

output "firebase_auth_domain" {
  description = "Auth domain of the sign-in SDK (web build VITE_FIREBASE_AUTH_DOMAIN)."
  value       = module.identity_platform.auth_domain
}

output "google_sign_in_enabled" {
  description = "True when the Google provider has its OAuth client (google_oauth_client_id)."
  value       = module.identity_platform.google_sign_in_enabled
}

# ---- GKE track (P16) ----

output "gke_cluster" {
  description = "GKE cluster name; null without gke_enabled."
  value       = local.gke ? module.gke[0].name : null
}

output "gke_dns_endpoint" {
  description = "DNS-based control plane endpoint (gcloud container clusters get-credentials --dns-endpoint); null without gke_enabled."
  value       = local.gke ? module.gke[0].dns_endpoint : null
}

output "gke_hosts" {
  description = "sslip.io hostnames (api, app, mobile, api_staging, app_staging, mobile_staging); null without gke_enabled."
  value       = local.gke ? module.ingress_ip[0].hosts : null
}

output "gke_domain_hosts" {
  description = "Production hosts on custom_domain (api, web, www, mobile); null without gke_enabled or custom_domain."
  value       = local.gke ? module.ingress_ip[0].domain_hosts : null
}

output "gke_ingress_address_names" {
  description = "Static address names for the Ingress annotation, by environment; null without gke_enabled."
  value       = local.gke ? module.ingress_ip[0].address_names : null
}

output "gke_service_accounts" {
  description = "Google service account email per GKE workload; null without gke_enabled."
  value       = local.gke ? module.gke_iam[0].emails : null
}

output "cloudsql_connection_name" {
  description = "Cloud SQL instance connection name for the Auth Proxy; null without gke_enabled."
  value       = local.gke ? module.cloudsql[0].connection_name : null
}

output "cloudsql_iam_users" {
  description = "DB_IAM_USER per workload; null without gke_enabled."
  value       = local.gke ? module.cloudsql[0].iam_user_names : null
}

output "clouddeploy_pipeline" {
  description = "Cloud Deploy delivery pipeline name; null without gke_enabled."
  value       = local.gke ? module.clouddeploy[0].pipeline : null
}

output "pubsub_topics" {
  description = "Topic names by environment and event; null without gke_enabled."
  value       = local.gke ? { for k, m in module.pubsub : k => m.topics } : null
}
