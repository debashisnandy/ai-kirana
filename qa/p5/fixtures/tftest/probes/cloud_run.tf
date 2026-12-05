# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_service" {
  value     = google_cloud_run_v2_service.this
  sensitive = true
}
