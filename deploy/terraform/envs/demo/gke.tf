# GKE track (execution-plan v4, P16): the proposed architecture next to the Cloud Run demo.
#
# Everything here exists only with gke_enabled = true, and none of it changes a Cloud Run
# resource: the first GKE plan must only add resources (P16 exit gate; U10 approves it). Cloud Run
# stays as the fallback until P22 retires it.
#
#   APIs → network → cluster (Autopilot) + Cloud SQL + Pub/Sub (prod and staging) + schedules
#   → identities (Workload Identity) → secrets → static IPs → Cloud Deploy pipeline.
# KEDA is installed by the separate root envs/demo-k8s (it needs the cluster to exist first).

locals {
  gke = var.gke_enabled

  gke_apis = toset([
    "compute.googleapis.com",            # VPC, NAT, static IPs
    "container.googleapis.com",          # GKE Autopilot
    "sqladmin.googleapis.com",           # Cloud SQL
    "servicenetworking.googleapis.com",  # Cloud SQL private IP
    "pubsub.googleapis.com",             # pipeline events
    "cloudscheduler.googleapis.com",     # daily day close
    "clouddeploy.googleapis.com",        # staging → canary releases
    "containerscanning.googleapis.com",  # Artifact Registry vulnerability scanning
    "iamcredentials.googleapis.com",     # signBlob for signed URLs
    "generativelanguage.googleapis.com", # Gemini Decisions API (key restricted to it, U9)
    "monitoring.googleapis.com",         # KEDA reads the Pub/Sub backlog
  ])

  # Web hosts of the GKE dashboards and mobile web, added to the sign-in authorized domains and
  # the browser key's referrers: the sslip.io hosts and, with custom_domain, the apex, www and m.
  gke_web_hosts = local.gke ? concat(
    [for k in ["app", "app_staging", "mobile", "mobile_staging"] : module.ingress_ip[0].hosts[k]],
    var.custom_domain == "" ? [] : [for k in ["web", "www", "mobile"] : module.ingress_ip[0].domain_hosts[k]],
  ) : []

  # Agent Engine runs outside the cluster and uses the same public gateway as the dashboard.
  gke_agent_api_url = !local.gke ? null : "https://${var.custom_domain != "" ? module.ingress_ip[0].domain_hosts["api"] : module.ingress_ip[0].hosts["api"]}"

  # Pub/Sub workloads (keys of module.gke_iam emails).
  pubsub_workloads = local.gke ? {
    for k in ["gateway", "voice", "transcript", "analysis", "record", "dlq", "keda"] : k => module.gke_iam[0].emails[k]
  } : {}
}

resource "google_project_service" "gke" {
  for_each = local.gke ? local.gke_apis : toset([])

  project            = var.project_id
  service            = each.key
  disable_on_destroy = false
}

module "network" {
  source     = "../../modules/network"
  count      = local.gke ? 1 : 0
  project_id = var.project_id
  region     = var.region
  depends_on = [google_project_service.gke]
}

module "gke_iam" {
  source                = "../../modules/gke_iam"
  count                 = local.gke ? 1 : 0
  project_id            = var.project_id
  data_bucket           = module.storage.bucket_name
  repository_location   = var.region
  repository_name       = module.artifact_registry.repository_id
  build_service_account = module.iam.emails["build"]
  gateway_secrets = {
    jwt   = module.secrets.jwt_secret_id
    agent = module.secrets.agent_password_secret_id
  }
  depends_on = [google_project_service.gke]
}

module "gke" {
  source               = "../../modules/gke"
  count                = local.gke ? 1 : 0
  project_id           = var.project_id
  region               = var.region
  network_id           = module.network[0].network_id
  subnet_id            = module.network[0].subnet_id
  pods_range_name      = module.network[0].pods_range_name
  services_range_name  = module.network[0].services_range_name
  node_service_account = module.gke_iam[0].emails["node"]
}

module "cloudsql" {
  source         = "../../modules/cloudsql"
  count          = local.gke ? 1 : 0
  project_id     = var.project_id
  region         = var.region
  network_id     = module.network[0].network_id
  psa_connection = module.network[0].psa_connection
  iam_users = {
    for k in ["gateway", "record", "analysis", "dlq", "migrate"] : k => module.gke_iam[0].emails[k]
  }
  migrator_reader = module.gke_iam[0].emails["migrate"]
}

module "pubsub" {
  source         = "../../modules/pubsub"
  for_each       = local.gke ? { prod = "", staging = "stg-" } : {}
  project_id     = var.project_id
  project_number = data.google_project.this.number
  region         = var.region
  prefix         = each.value
  workloads      = local.pubsub_workloads
  labels         = merge(local.labels, { env = each.key })
  depends_on     = [google_project_service.gke]
}

module "scheduler" {
  source     = "../../modules/scheduler"
  for_each   = local.gke ? { prod = "galla-", staging = "galla-stg-" } : {}
  project_id = var.project_id
  region     = var.region
  prefix     = each.value
  topic_id   = module.pubsub[each.key].day_close_topic_id
}

module "gke_secrets" {
  source           = "../../modules/gke_secrets"
  count            = local.gke ? 1 : 0
  project_id       = var.project_id
  region           = var.region
  decisions_reader = module.gke_iam[0].emails["transcript"]
  internal_token_readers = {
    for k in ["gateway", "record", "analysis", "transcript"] : k => module.gke_iam[0].emails[k]
  }
}

module "ingress_ip" {
  source     = "../../modules/ingress_ip"
  count      = local.gke ? 1 : 0
  project_id = var.project_id
  domain     = var.custom_domain
  depends_on = [google_project_service.gke]
}

module "clouddeploy" {
  source                 = "../../modules/clouddeploy"
  count                  = local.gke ? 1 : 0
  project_id             = var.project_id
  region                 = var.region
  cluster_id             = module.gke[0].id
  deploy_service_account = module.gke_iam[0].emails["deploy"]
  build_service_account  = module.iam.emails["build"]
}
