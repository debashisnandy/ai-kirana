output "network_id" {
  description = "VPC id (projects/P/global/networks/NAME), for the cluster and Cloud SQL."
  value       = google_compute_network.this.id
}

output "network_name" {
  description = "VPC name."
  value       = google_compute_network.this.name
}

output "subnet_id" {
  description = "GKE subnet id."
  value       = google_compute_subnetwork.gke.id
}

output "pods_range_name" {
  description = "Secondary range name for pods."
  value       = "pods"
}

output "services_range_name" {
  description = "Secondary range name for services."
  value       = "services"
}

output "psa_connection" {
  description = "Private Service Access connection id; Cloud SQL depends on it."
  value       = google_service_networking_connection.psa.id
}
