# GKE Autopilot cluster of the GKE track (execution-plan P16, ADR-028).
#
#   * Regional Autopilot in var.region; Workload Identity is always on in Autopilot, so pods use
#     their own Google service accounts and no key ever exists.
#   * Private nodes (no public IPs). The control plane is reached only through its DNS-based
#     endpoint, where every call is checked by IAM; the IP endpoints are closed.
#   * Nodes run as a dedicated service account with logging, monitoring and image pull rights only
#     (instead of the Compute Engine default account).
#   * Secret Manager add-on on: secrets reach pods as mounted files, never as Kubernetes Secrets.
#   * Deletion protection on: removing the cluster needs a deliberate change first.

resource "google_container_cluster" "this" {
  project          = var.project_id
  name             = var.name
  location         = var.region
  enable_autopilot = true

  network    = var.network_id
  subnetwork = var.subnet_id

  ip_allocation_policy {
    cluster_secondary_range_name  = var.pods_range_name
    services_secondary_range_name = var.services_range_name
  }

  private_cluster_config {
    enable_private_nodes = true
  }

  control_plane_endpoints_config {
    dns_endpoint_config {
      allow_external_traffic = true
    }
    ip_endpoints_config {
      enabled = false
    }
  }

  cluster_autoscaling {
    auto_provisioning_defaults {
      service_account = var.node_service_account
      oauth_scopes    = ["https://www.googleapis.com/auth/cloud-platform"]
    }
  }

  # Secret Manager add-on: pods mount their own secrets as files (SecretProviderClass, provider
  # gke), read with the pod's Workload Identity. No Kubernetes Secret holds a value.
  secret_manager_config {
    enabled = true
  }

  release_channel {
    channel = "REGULAR"
  }

  deletion_protection = var.deletion_protection
}
