# Cluster add-ons of the GKE track (execution-plan P16): KEDA, which scales the Pub/Sub consumers
# (voice 0–5, transcript 0–5, record 0–3, dlq 0–1) on subscription backlog.
#
# A separate root because it needs Kubernetes access, which exists only once envs/demo has
# created the cluster (make gke-infra runs envs/demo first, then this). It reaches the private
# cluster through the DNS-based endpoint with the caller's Google token: IAM checks every call,
# and the endpoint's certificate is publicly trusted, so no cluster CA is handled here.
#
# KEDA's operator runs as galla-keda through Workload Identity (pubsub module: roles/pubsub.viewer
# on each subscription; gke_iam: monitoring.viewer). No key, no secret.

data "google_client_config" "this" {}

data "google_container_cluster" "this" {
  project  = var.project_id
  name     = var.cluster_name
  location = var.region
}

locals {
  dns_endpoint = data.google_container_cluster.this.control_plane_endpoints_config[0].dns_endpoint_config[0].endpoint
  keda_sa      = "${var.keda_account_id}@${var.project_id}.iam.gserviceaccount.com"
}

provider "helm" {
  kubernetes = {
    host  = "https://${local.dns_endpoint}"
    token = data.google_client_config.this.access_token
  }
}

resource "helm_release" "keda" {
  name             = "keda"
  repository       = "https://kedacore.github.io/charts"
  chart            = "keda"
  version          = var.keda_chart_version
  namespace        = "keda"
  create_namespace = true
  atomic           = true
  timeout          = 600

  values = [yamlencode({
    podIdentity = {
      gcp = {
        enabled              = true
        gcpIAMServiceAccount = local.keda_sa
      }
    }
    serviceAccount = {
      operator = {
        name = "keda-operator" # bound in modules/gke_iam: [keda/keda-operator]
      }
    }
    # Autopilot bills requests; keep them small for the demo.
    resources = {
      operator = {
        requests = { cpu = "100m", memory = "128Mi" }
        limits   = { memory = "256Mi" }
      }
      metricServer = {
        requests = { cpu = "100m", memory = "128Mi" }
        limits   = { memory = "256Mi" }
      }
      webhooks = {
        requests = { cpu = "50m", memory = "64Mi" }
        limits   = { memory = "128Mi" }
      }
    }
  })]
}
