output "api_url" {
  description = "galla-api URL (smoke.sh, mobile app GALLA_API_URL); null before the first image deploy."
  value       = local.deploy ? module.api[0].uri : null
}

output "web_url" {
  description = "galla-web URL (owner dashboard); null before the first image deploy."
  value       = local.deploy ? module.web[0].uri : null
}

output "agent_engine" {
  description = "Agent Engine resource name of the Galla Assistant; null before the first image deploy."
  value       = local.deploy ? module.agent_engine[0].name : null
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
  value       = local.deploy ? module.gemini_enterprise[0].registered : false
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
  description = "Login of the agent (and of the cloud smoke test)."
  value       = var.agent_email
}

output "shop_id" {
  description = "Shop the agent answers for (and that the cloud smoke test reads)."
  value       = var.shop_id
}
