# Offline tests of the GKE network (Google provider mocked).

mock_provider "google" {}

variables {
  project_id = "galla-demo-123"
  region     = "asia-south1"
}

run "private_network" {
  command = apply

  assert {
    condition     = google_compute_network.this.auto_create_subnetworks == false
    error_message = "custom subnets only"
  }
  assert {
    condition     = google_compute_subnetwork.gke.private_ip_google_access && google_compute_subnetwork.gke.region == "asia-south1"
    error_message = "Private Google Access in Mumbai"
  }
  assert {
    condition     = toset([for r in google_compute_subnetwork.gke.secondary_ip_range : r.range_name]) == toset(["pods", "services"])
    error_message = "pods and services ranges"
  }
  assert {
    condition     = google_compute_global_address.psa.purpose == "VPC_PEERING" && google_compute_global_address.psa.address_type == "INTERNAL"
    error_message = "Cloud SQL uses a private peering range"
  }
  assert {
    condition     = google_service_networking_connection.psa.service == "servicenetworking.googleapis.com"
    error_message = "Private Service Access connection"
  }
}

run "rejects_bad_cidr" {
  command = plan
  variables {
    pods_cidr = "10.20.0.0"
  }
  expect_failures = [var.pods_cidr]
}
