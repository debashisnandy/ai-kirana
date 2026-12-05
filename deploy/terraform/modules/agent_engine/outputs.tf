output "name" {
  description = "Resource name, projects/P/locations/R/reasoningEngines/ID (input of the Gemini Enterprise registration)."
  value       = google_vertex_ai_reasoning_engine.agent.name
}

output "source_sha256" {
  description = "SHA-256 (base64) of the uploaded source archive."
  value       = data.archive_file.source.output_base64sha256
}
