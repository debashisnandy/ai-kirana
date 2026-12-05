# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_api" {
  value     = module.api
  sensitive = true
}
output "qa_web" {
  value     = module.web
  sensitive = true
}
output "qa_ae" {
  value     = module.agent_engine
  sensitive = true
}
output "qa_ge" {
  value     = module.gemini_enterprise
  sensitive = true
}
output "qa_storage" {
  value     = module.storage
  sensitive = true
}
output "qa_secrets" {
  value     = module.secrets
  sensitive = true
}
output "qa_iam" {
  value     = module.iam
  sensitive = true
}
output "qa_ar" {
  value     = module.artifact_registry
  sensitive = true
}
