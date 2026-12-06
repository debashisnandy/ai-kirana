# Galla AI demo environment (execution-plan P5/P7): everything after bootstrap.
#
# make cloud-up applies this in two passes:
#   step 2  -target = iam, artifact_registry, storage, secrets   (no image needed)
#   step 4  -var image_tag=<commit>                               (services, agent, registration)
# Without image_tag no service is planned, so a plain plan/apply never deploys a missing image.

data "google_project" "this" {
  project_id = var.project_id
}

locals {
  deploy = var.image_tag != ""
  # The agent account and the agent itself exist only once a real shop id is known (P12): an
  # empty shop_id runs the API without an agent account and skips Agent Engine and registration.
  agent        = var.shop_id != ""
  deploy_agent = local.deploy && local.agent
  judge        = var.judge_identity_uid != "" && var.judge_identity_email != ""
  # Cloud Run URLs are deterministic (https://SERVICE-PROJECTNUMBER.REGION.run.app), so the web
  # host is known before galla-web exists (same rule as make images).
  web_host     = "galla-web-${data.google_project.this.number}.${var.region}.run.app"
  agent_dir    = abspath("${path.module}/../../../../agent")
  data_bucket  = var.data_bucket_name != "" ? var.data_bucket_name : "${var.project_id}-galla-data"
  agent_region = var.agent_engine_region != "" ? var.agent_engine_region : var.region
  # ADR-002: data and models stay in Mumbai. Other regions are allowed but always visible.
  residency_region = "asia-south1"
  labels = {
    app = "galla"
    env = "demo"
  }
}

# Service accounts: api, web, agent, build.
module "iam" {
  source     = "../../modules/iam"
  project_id = var.project_id
}

# Images galla-api and galla-web (pushed by cloudbuild.yaml with the build account) and the
# private bucket of uploaded build sources (read only by the build account).
module "artifact_registry" {
  source        = "../../modules/artifact_registry"
  project_id    = var.project_id
  region        = var.region
  repository_id = var.repository_id
  writer_email  = module.iam.emails["build"]
}

# Data bucket mounted by galla-api at DATA_DIR; audio deleted after audio_retention_days.
module "storage" {
  source               = "../../modules/storage"
  project_id           = var.project_id
  region               = var.region
  bucket_name          = local.data_bucket
  audio_retention_days = var.audio_retention_days
  object_users         = { api = module.iam.emails["api"] }
  force_destroy        = var.allow_data_loss
  audio_web_origins    = [for host in local.gke_web_hosts : "https://${host}"]
}

# JWT secret (generated) and agent password (TF_VAR_agent_password).
module "secrets" {
  source         = "../../modules/secrets"
  project_id     = var.project_id
  region         = var.region
  agent_password = var.agent_password
  jwt_accessors  = { api = module.iam.emails["api"] }
  # galla-api reads the agent password only when the agent account is on (AGENT_PASSWORD).
  agent_password_accessors = merge(
    { agent = module.iam.emails["agent"] },
    local.agent ? { api = module.iam.emails["api"] } : {},
  )
}

# Identity Platform: Google sign-in and the prototype judge's password sign-in. Part of the base
# infra (step 2), because the web image needs its API key at build time.
module "identity_platform" {
  source     = "../../modules/identity_platform"
  project_id = var.project_id
  authorized_domains = concat([
    "localhost",
    local.web_host,
    "${var.project_id}.firebaseapp.com",
  ], local.gke_web_hosts) # GKE dashboard and mobile web hosts (gke.tf): sslip.io and custom_domain
  allowed_referrers = concat([
    "https://${local.web_host}/*",
    "https://${var.project_id}.firebaseapp.com/*",
    "http://localhost/*",
  ], [for h in local.gke_web_hosts : "https://${h}/*"])
  google_oauth_client_id     = var.google_oauth_client_id
  google_oauth_client_secret = var.google_oauth_client_secret
  judge_password_enabled     = local.judge
}

# galla-api: Go backend calling Gemini in asia-south1 (ADR-002). One instance: file store.
module "api" {
  source = "../../modules/cloud_run"
  count  = local.deploy ? 1 : 0

  project_id            = var.project_id
  region                = var.region
  name                  = "galla-api"
  image                 = "${module.artifact_registry.repository_url}/galla-api:${var.image_tag}"
  port                  = 8080
  service_account_email = module.iam.emails["api"]
  max_instances         = 1
  data_bucket           = module.storage.bucket_name
  labels                = local.labels

  # Real Gemini through the service account (metadata server). GEMINI_ENDPOINT and
  # GEMINI_STATIC_TOKEN are for the local fake only and are never set here.
  # The backend wants AGENT_EMAIL, AGENT_PASSWORD and AGENT_SHOP_ID all three or none.
  env = merge(
    {
      DATA_DIR             = "data"
      GOOGLE_CLOUD_PROJECT = var.project_id
      GEMINI_LOCATION      = var.gemini_location
      GEMINI_AUDIO_MODEL   = var.gemini_audio_model
      GEMINI_TEXT_MODEL    = var.gemini_text_model
      IDENTITY_PROJECT_ID  = var.project_id
    },
    local.agent ? { AGENT_EMAIL = var.agent_email, AGENT_SHOP_ID = var.shop_id } : {},
    local.judge ? { JUDGE_IDENTITY_UID = var.judge_identity_uid, JUDGE_IDENTITY_EMAIL = var.judge_identity_email } : {},
  )
  secret_env = merge(
    { JWT_SECRET = { secret = module.secrets.jwt_secret_id } },
    local.agent ? { AGENT_PASSWORD = { secret = module.secrets.agent_password_secret_id } } : {},
  )

  # The secret version and its accessor binding must exist before the first revision starts.
  depends_on = [module.secrets]
}

# galla-web: static dashboard (nginx). The API URL is built into the image (cloudbuild _API_URL).
module "web" {
  source = "../../modules/cloud_run"
  count  = local.deploy ? 1 : 0

  project_id            = var.project_id
  region                = var.region
  name                  = "galla-web"
  image                 = "${module.artifact_registry.repository_url}/galla-web:${var.image_tag}"
  port                  = 5173
  service_account_email = module.iam.emails["web"]
  max_instances         = 2
  labels                = local.labels
}

# Galla Assistant on Agent Engine, reading the API above (P3, ADR-026). Skipped while shop_id is
# empty (no shop to answer for yet).
# No depends_on here: it would defer the source archive to apply time (QA D-99). The secret
# version (which waits for its access binding) orders the engine after the password instead.
module "agent_engine" {
  source = "../../modules/agent_engine"
  count  = local.deploy_agent ? 1 : 0

  project_id              = var.project_id
  region                  = local.agent_region
  agent_dir               = local.agent_dir
  archive_path            = "${path.module}/.build/galla-agent-source.tar.gz"
  service_account_email   = module.iam.emails["agent"]
  password_secret_id      = module.secrets.agent_password_secret_id
  password_secret_version = module.secrets.agent_password_version
  env = {
    GALLA_API_URL     = local.gke ? local.gke_agent_api_url : module.api[0].uri
    GALLA_API_EMAIL   = var.agent_email
    GALLA_SHOP_ID     = var.shop_id
    GALLA_AGENT_MODEL = var.agent_model
  }
}

# Registration in the Gemini Enterprise app (skipped while gemini_enterprise_app_id or shop_id is
# empty).
module "gemini_enterprise" {
  source = "../../modules/gemini_enterprise"
  count  = local.deploy_agent ? 1 : 0

  project_id       = var.project_id
  location         = var.gemini_enterprise_location
  app_id           = var.gemini_enterprise_app_id
  reasoning_engine = module.agent_engine[0].name
  agent_dir        = local.agent_dir
  python           = var.python
}

# ADR-002 (Q-2): Cloud Run, data, secrets and Gemini calls stay in Mumbai. Another region is
# accepted (it may be needed in P9) but every plan prints this warning.
check "adr_002_residency" {
  assert {
    condition     = var.region == local.residency_region && var.gemini_location == local.residency_region
    error_message = "ADR-002: region (${var.region}) and gemini_location (${var.gemini_location}) should be asia-south1 (Mumbai); data or model calls would leave the Mumbai region."
  }
}

# ADR-002 (Q-2): the agent may need another region if Agent Engine is not in Mumbai (decided in
# P9). Allowed as a documented exception, never silently.
check "adr_002_agent_region" {
  assert {
    condition     = local.agent_region == local.residency_region
    error_message = "ADR-002: the Agent Engine region (${local.agent_region}) is not asia-south1; record this as an ADR-002 exception (P9)."
  }
}
