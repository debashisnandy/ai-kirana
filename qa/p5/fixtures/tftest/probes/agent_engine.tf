# P5 QA probe (scratch copy only, never in the repo tree): exposes resources as outputs so
# terraform test can assert on child-module wiring (TFT-V). Outputs only; no behaviour change.

output "qa_engine" {
  value     = google_vertex_ai_reasoning_engine.agent
  sensitive = true
}
