# Every variable is documented in terraform.tfvars.example (exit gate of P5).

variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id: 6-30 lower-case letters, digits or hyphens, starting with a letter."
  }
}

variable "region" {
  description = "Region of Cloud Run, the bucket, the images and the secrets, e.g. asia-south1 (ADR-002: any other region gives a warning)."
  type        = string
  default     = "asia-south1"

  validation {
    condition     = can(regex("^[a-z]+-[a-z]+[0-9]+$", var.region))
    error_message = "region: a Google Cloud region id such as asia-south1."
  }
}

variable "image_tag" {
  description = "Tag of galla-api and galla-web to deploy, e.g. the git commit 3f2c1ab. Empty: deploy no service (step 2)."
  type        = string
  default     = ""

  validation {
    condition     = var.image_tag == "" || can(regex("^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$", var.image_tag))
    error_message = "image_tag: a Docker tag (letters, digits, '_', '.', '-'; up to 128), or empty."
  }
  validation {
    condition     = lower(var.image_tag) != "latest"
    error_message = "image_tag: use the commit tag, not latest (a moving tag cannot be rolled back)."
  }
}

variable "repository_id" {
  description = "Artifact Registry repository id, e.g. galla."
  type        = string
  default     = "galla"
}

variable "data_bucket_name" {
  description = "Data bucket name. Empty: <project_id>-galla-data."
  type        = string
  default     = ""
}

variable "audio_retention_days" {
  description = "Days before uploaded audio is deleted, e.g. 30."
  type        = number
  default     = 30
}

variable "allow_data_loss" {
  description = "Let terraform destroy delete the data bucket with its contents, e.g. false (default: shop data is kept)."
  type        = bool
  default     = false
}

variable "gemini_location" {
  description = "Gemini endpoint location of galla-api, e.g. asia-south1 (ADR-002; not global)."
  type        = string
  default     = "asia-south1"

  validation {
    condition     = var.gemini_location != "global" && can(regex("^[a-z]+-[a-z]+[0-9]+$", var.gemini_location))
    error_message = "gemini_location: a regional location such as asia-south1; global gives no data residency (ADR-002)."
  }
}

variable "gemini_audio_model" {
  # gemini-3.5-flash, not -lite: on 6 Dec -lite romanized the real Hindi/Bengali clips or wrote
  # Bengali in Devanagari, so the native-script evidence failed (P11, docs/accuracy.md).
  description = "Transcription model, e.g. gemini-3.5-flash (ADR-003; P11 measured -lite as unreliable for native script)."
  type        = string
  default     = "gemini-3.5-flash"

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9._-]{0,127}$", var.gemini_audio_model))
    error_message = "gemini_audio_model: a model id (lower-case letters, digits, '.', '_', '-'; same rule as the backend)."
  }
}

variable "gemini_text_model" {
  description = "Extraction model, e.g. gemini-3.5-flash (ADR-003)."
  type        = string
  default     = "gemini-3.5-flash"

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9._-]{0,127}$", var.gemini_text_model))
    error_message = "gemini_text_model: a model id (lower-case letters, digits, '.', '_', '-'; same rule as the backend)."
  }
}

variable "agent_engine_region" {
  description = "Agent Engine region, e.g. asia-south1. Empty: same as region. A region outside asia-south1 gives an ADR-002 warning; the final choice is made in P9 when availability is known."
  type        = string
  default     = ""

  validation {
    condition     = var.agent_engine_region == "" || can(regex("^[a-z]+-[a-z]+[0-9]+$", var.agent_engine_region))
    error_message = "agent_engine_region: a regional location such as asia-south1 (never global), or empty for region."
  }
}

variable "agent_model" {
  description = "Model of the Galla Assistant, e.g. gemini-3.5-flash."
  type        = string
  default     = "gemini-3.5-flash"

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9._-]{0,127}$", var.agent_model))
    error_message = "agent_model: a model id (same rule as the agent's config)."
  }
}

variable "agent_email" {
  description = "Email of the agent's read-only service account in the API, e.g. agent@galla.app. No default: there is no default account (v3)."
  type        = string

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+$", var.agent_email))
    error_message = "agent_email: an email address."
  }
}

variable "agent_password" {
  description = "Password of agent_email, e.g. a 20+ character random value. Pass as TF_VAR_agent_password; never in terraform.tfvars."
  type        = string
  sensitive   = true

  # Same minimum as the backend's AGENT_PASSWORD (v3 P6).
  validation {
    condition     = length(var.agent_password) >= 20 && trimspace(var.agent_password) == var.agent_password
    error_message = "agent_password: at least 20 characters, no leading or trailing spaces."
  }
}

variable "shop_id" {
  description = "Shop the agent answers for, e.g. shop-84ca420b4596 (from the owner's Settings after Google sign-up). Empty: no agent account, no Agent Engine, no registration."
  type        = string
  default     = ""

  validation {
    condition     = var.shop_id == "" || can(regex("^[A-Za-z0-9_-]{1,64}$", var.shop_id))
    error_message = "shop_id: letters, digits, '-' or '_' (same rule as the agent's config), or empty."
  }
}

variable "gemini_enterprise_app_id" {
  description = "Gemini Enterprise app id to register the agent in, e.g. galla-app_1733400000. Empty: no registration."
  type        = string
  default     = ""

  # Checked here too, so a bad value fails before the first image deploy (QA D-113).
  validation {
    condition     = var.gemini_enterprise_app_id == "" || can(regex("^[a-z0-9][a-z0-9_-]{0,62}$", var.gemini_enterprise_app_id))
    error_message = "gemini_enterprise_app_id: lower-case letters, digits, '-' or '_' (up to 63), or empty."
  }
}

variable "gemini_enterprise_location" {
  description = "Gemini Enterprise app location: global, us or eu (no Indian location exists: a documented ADR-002 exception)."
  type        = string
  default     = "global"

  validation {
    condition     = contains(["global", "us", "eu"], var.gemini_enterprise_location)
    error_message = "gemini_enterprise_location: global, us or eu."
  }
}

variable "python" {
  description = "Python with httpx, used by the registration step, e.g. python3 or /path/to/deploy/.venv/bin/python."
  type        = string
  default     = "python3"

  validation {
    condition     = can(regex("^[A-Za-z0-9_./-]+$", var.python))
    error_message = "python: a command or path (letters, digits, '_', '.', '/', '-')."
  }
}

variable "google_oauth_client_id" {
  description = "OAuth web client id for Google sign-in (execution-plan §5 U4), e.g. 1234-abc.apps.googleusercontent.com. Empty: Identity Platform without the Google provider yet."
  type        = string
  default     = ""
}

variable "google_oauth_client_secret" {
  description = "Secret of that OAuth client. Pass as TF_VAR_google_oauth_client_secret; never in terraform.tfvars."
  type        = string
  default     = ""
  sensitive   = true
}

variable "judge_identity_uid" {
  description = "Identity Platform UID of the pre-provisioned judge account. Leave both judge_identity_* values empty to disable judge sign-in."
  type        = string
  default     = ""

  validation {
    condition     = var.judge_identity_uid == "" || can(regex("^[^\\s]{1,128}$", var.judge_identity_uid))
    error_message = "judge_identity_uid: 1-128 characters without whitespace, or empty."
  }
}

variable "judge_identity_email" {
  description = "Email of the pre-provisioned judge account. Its password is managed by Identity Platform."
  type        = string
  default     = ""

  validation {
    condition     = var.judge_identity_email == "" || can(regex("^[^@\\s]+@[^@\\s]+$", var.judge_identity_email))
    error_message = "judge_identity_email: an email address, or empty."
  }
  validation {
    condition     = (var.judge_identity_email == "") == (var.judge_identity_uid == "")
    error_message = "Set judge_identity_email and judge_identity_uid together, or leave both empty."
  }
}

# ---- GKE track (execution-plan v4, P16) ----

variable "gke_enabled" {
  description = "Create the GKE track (cluster, Cloud SQL, Pub/Sub, Cloud Deploy...), e.g. true. Set it in terraform.tfvars, not with -var: once applied, every later apply (make deploy, cloud-down) must see true, or it plans to remove the track."
  type        = bool
  default     = false
}

variable "custom_domain" {
  description = "Optional custom domain of the GKE production Ingress, e.g. galla-ai.in. Its DNS (A records for @, m and api, and www) must point at the prod static IP. Empty = sslip.io hosts only."
  type        = string
  default     = ""
}
