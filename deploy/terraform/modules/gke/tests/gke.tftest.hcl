# Offline tests of the Autopilot cluster (Google provider mocked).

mock_provider "google" {}

variables {
  project_id           = "galla-demo-123"
  region               = "asia-south1"
  network_id           = "projects/galla-demo-123/global/networks/galla-vpc"
  subnet_id            = "projects/galla-demo-123/regions/asia-south1/subnetworks/galla-gke"
  pods_range_name      = "pods"
  services_range_name  = "services"
  node_service_account = "galla-gke-node@galla-demo-123.iam.gserviceaccount.com"
}

run "autopilot_regional_private" {
  command = apply

  assert {
    condition     = google_container_cluster.this.enable_autopilot && google_container_cluster.this.location == "asia-south1"
    error_message = "regional Autopilot in Mumbai"
  }
  assert {
    condition     = google_container_cluster.this.private_cluster_config[0].enable_private_nodes
    error_message = "private nodes"
  }
  assert {
    condition     = google_container_cluster.this.control_plane_endpoints_config[0].ip_endpoints_config[0].enabled == false
    error_message = "IP endpoints closed; DNS endpoint (IAM) only"
  }
  assert {
    condition     = google_container_cluster.this.deletion_protection
    error_message = "deletion protection on"
  }
  assert {
    condition     = google_container_cluster.this.cluster_autoscaling[0].auto_provisioning_defaults[0].service_account == "galla-gke-node@galla-demo-123.iam.gserviceaccount.com"
    error_message = "nodes run as the dedicated node account"
  }
  assert {
    condition     = google_container_cluster.this.release_channel[0].channel == "REGULAR"
    error_message = "release channel REGULAR"
  }
  assert {
    condition     = google_container_cluster.this.secret_manager_config[0].enabled
    error_message = "Secret Manager add-on on (secrets as files)"
  }
  assert {
    condition     = output.workload_pool == "galla-demo-123.svc.id.goog"
    error_message = "workload pool"
  }
}
