# Identities of the GKE track (execution-plan P16): one Google service account per workload,
# each bound by Workload Identity to exactly one Kubernetes service account per namespace, with
# least-privilege roles. No keys, and never owner, editor, storage.admin or cloudsql.admin.
#
#   gateway    api-gateway        Cloud SQL login; data bucket; signs URLs as itself; JWT secret
#   voice      voice-service      Vertex AI (Gemini audio); data bucket
#   transcript transcript-service Vertex AI (fallback labels); data bucket; (Decisions key: gke_secrets)
#   analysis   analysis-service   Vertex AI; data bucket; Cloud SQL login (read-only role in SQL)
#   record     record-service     Cloud SQL login; data bucket
#   dlq        dlq-handler        Cloud SQL login
#   migrate    migrate Job        Cloud SQL login; reads the migrator password (cloudsql module)
#   keda       KEDA operator      reads Pub/Sub backlog (monitoring.viewer)
#   deploy     Cloud Deploy       deploys to the cluster (not a pod identity)
#   node       Autopilot nodes    logs, metrics, image pulls (not a pod identity)
# Pub/Sub rights are granted per topic and subscription in the pubsub module.

locals {
  accounts = {
    gateway    = { id = "${var.prefix}-gw", name = "Galla api-gateway (GKE)", ksa = "api-gateway" }
    voice      = { id = "${var.prefix}-voice", name = "Galla voice-service (GKE)", ksa = "voice-service" }
    transcript = { id = "${var.prefix}-transcript", name = "Galla transcript-service (GKE)", ksa = "transcript-service" }
    analysis   = { id = "${var.prefix}-analysis", name = "Galla analysis-service (GKE)", ksa = "analysis-service" }
    record     = { id = "${var.prefix}-record", name = "Galla record-service (GKE)", ksa = "record-service" }
    dlq        = { id = "${var.prefix}-dlq", name = "Galla dlq-handler (GKE)", ksa = "dlq-handler" }
    migrate    = { id = "${var.prefix}-migrate", name = "Galla schema migrations (GKE Job)", ksa = "migrate" }
    keda       = { id = "${var.prefix}-keda", name = "KEDA operator (GKE)", ksa = "" }
    deploy     = { id = "${var.prefix}-deploy", name = "Galla Cloud Deploy execution", ksa = "" }
    node       = { id = "${var.prefix}-gke-node", name = "Galla GKE nodes", ksa = "" }
  }

  # Workload Identity: (account, namespace, Kubernetes service account). KEDA runs in its own namespace.
  wi = merge(
    merge([for k, a in local.accounts : {
      for ns in var.namespaces : "${k}/${ns}" => { account = k, member = "serviceAccount:${var.project_id}.svc.id.goog[${ns}/${a.ksa}]" }
    } if a.ksa != ""]...),
    { "keda/keda" = { account = "keda", member = "serviceAccount:${var.project_id}.svc.id.goog[keda/keda-operator]" } },
  )

  project_roles = merge(
    { for k in ["voice", "transcript", "analysis"] : "${k}-aiplatform" => { account = k, role = "roles/aiplatform.user" } },
    { for k in ["gateway", "record", "analysis", "dlq", "migrate"] : "${k}-sqlclient" => { account = k, role = "roles/cloudsql.client" } },
    { for k in ["gateway", "record", "analysis", "dlq", "migrate"] : "${k}-sqluser" => { account = k, role = "roles/cloudsql.instanceUser" } },
    { "keda-monitoring" = { account = "keda", role = "roles/monitoring.viewer" } },
    { for r in ["roles/logging.logWriter", "roles/monitoring.metricWriter", "roles/monitoring.viewer", "roles/stackdriver.resourceMetadata.writer", "roles/autoscaling.metricsWriter"] :
    "node-${r}" => { account = "node", role = r } },
    { for r in ["roles/container.developer", "roles/clouddeploy.jobRunner", "roles/logging.logWriter"] :
    "deploy-${r}" => { account = "deploy", role = r } },
  )

  bucket_users = ["gateway", "voice", "transcript", "analysis", "record"]
}

resource "google_service_account" "this" {
  for_each = local.accounts

  project      = var.project_id
  account_id   = each.value.id
  display_name = each.value.name
}

resource "google_service_account_iam_member" "workload_identity" {
  for_each = local.wi

  service_account_id = google_service_account.this[each.value.account].name
  role               = "roles/iam.workloadIdentityUser"
  member             = each.value.member
}

resource "google_project_iam_member" "this" {
  for_each = local.project_roles

  project = var.project_id
  role    = each.value.role
  member  = "serviceAccount:${google_service_account.this[each.value.account].email}"
}

# Object read and write on the data bucket only (no bucket admin).
resource "google_storage_bucket_iam_member" "data" {
  for_each = toset(local.bucket_users)

  bucket = var.data_bucket
  role   = "roles/storage.objectUser"
  member = "serviceAccount:${google_service_account.this[each.key].email}"
}

# api-gateway signs V4 URLs through IAM signBlob as itself (no key in the pod).
resource "google_service_account_iam_member" "gateway_signs_as_itself" {
  service_account_id = google_service_account.this["gateway"].name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = "serviceAccount:${google_service_account.this["gateway"].email}"
}

# Nodes pull images from the Galla repository only.
resource "google_artifact_registry_repository_iam_member" "node_reader" {
  project    = var.project_id
  location   = var.repository_location
  repository = var.repository_name
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:${google_service_account.this["node"].email}"
}

# Cloud Build creates Cloud Deploy releases that run as the deploy account.
resource "google_project_iam_member" "build_releaser" {
  project = var.project_id
  role    = "roles/clouddeploy.releaser"
  member  = "serviceAccount:${var.build_service_account}"
}

resource "google_project_iam_member" "build_scan_reader" {
  project = var.project_id
  role    = "roles/containeranalysis.occurrences.viewer"
  member  = "serviceAccount:${var.build_service_account}"
}

resource "google_storage_bucket_iam_member" "migrate_legacy_store" {
  bucket = var.data_bucket
  role   = "roles/storage.objectViewer"
  member = "serviceAccount:${google_service_account.this["migrate"].email}"

  condition {
    title      = "read-legacy-store"
    expression = "resource.name == 'projects/_/buckets/${var.data_bucket}/objects/store.json'"
  }
}

resource "google_service_account_iam_member" "build_acts_as_deploy" {
  service_account_id = google_service_account.this["deploy"].name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:${var.build_service_account}"
}

# The gateway verifies and issues session tokens (JWT secret) and, with the agent on, checks the
# agent's password. Granted on the existing secrets only.
resource "google_secret_manager_secret_iam_member" "gateway" {
  for_each = var.gateway_secrets

  project   = var.project_id
  secret_id = each.value
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.this["gateway"].email}"
}
