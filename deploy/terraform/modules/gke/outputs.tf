output "id" {
  description = "Cluster id (projects/P/locations/R/clusters/NAME), for Cloud Deploy targets."
  value       = google_container_cluster.this.id
}

output "name" {
  description = "Cluster name."
  value       = google_container_cluster.this.name
}

output "workload_pool" {
  description = "Workload Identity pool, e.g. P.svc.id.goog."
  value       = "${var.project_id}.svc.id.goog"
}

output "dns_endpoint" {
  description = "DNS-based control plane endpoint (IAM-checked), for gcloud get-credentials --dns-endpoint."
  value       = try(google_container_cluster.this.control_plane_endpoints_config[0].dns_endpoint_config[0].endpoint, "")
}
