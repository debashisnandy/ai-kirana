# Pub/Sub topics and subscriptions of the GKE pipeline (execution-plan §3.8, P16, ADR-014/016).
# One instance per environment: prefix "" (production) or "stg-" (staging).
#
#   * Six topics. Each consumer has its own pull subscription with a dead-letter topic
#     dlq.<subscription> after 5 delivery attempts (record-day: 12, below), a retry backoff of
#     10–600 s and 7 days of retention. The dlq-handler reads every dead-letter topic.
#   * record-day carries "Process now" day.close events, which record-service nacks
#     (ErrDayNotReady) until every chunk of the day is cleaned, for up to 30 minutes (ADR-015).
#     With 10–600 s backoff, 5 attempts dead-letter it after about 3 minutes and the run never
#     reaches DONE (P22 staging smoke). 12 attempts span about an hour, beyond the 30-minute cap.
#   * Messages carry IDs only (internal/events); nothing here can see content.
#   * The Pub/Sub service agent may publish to the dead-letter topics and acknowledge the source
#     subscriptions; that is how Pub/Sub moves a message to the DLQ.
#   * Publish and subscribe rights are granted per topic and per subscription, never project-wide.

locals {
  topics = ["audio.uploaded", "transcript.ready", "transcript.cleaned", "day.close", "day.ready", "analysis.ready"]

  # subscription => { topic, consumer, ack deadline, delivery attempts before the DLQ }.
  # Names match backend internal/events.
  subscriptions = {
    "voice"                 = { topic = "audio.uploaded", consumer = "voice", ack = 600, attempts = 5 }
    "transcript"            = { topic = "transcript.ready", consumer = "transcript", ack = 120, attempts = 5 }
    "record-status"         = { topic = "transcript.ready", consumer = "record", ack = 120, attempts = 5 }
    "record-status-cleaned" = { topic = "transcript.cleaned", consumer = "record", ack = 120, attempts = 5 }
    "record-day"            = { topic = "day.close", consumer = "record", ack = 120, attempts = 12 }
    "analysis"              = { topic = "day.ready", consumer = "analysis", ack = 600, attempts = 5 }
    "record"                = { topic = "analysis.ready", consumer = "record", ack = 120, attempts = 5 }
  }

  # topic => consumer keys that publish to it.
  publishers = {
    "audio.uploaded"     = ["gateway"]
    "transcript.ready"   = ["voice"]
    "transcript.cleaned" = ["transcript"]
    "day.close"          = ["gateway"]
    "day.ready"          = ["record"]
    "analysis.ready"     = ["analysis"]
  }

  publisher_bindings = merge([
    for t, ws in local.publishers : { for w in ws : "${t}/${w}" => { topic = t, workload = w } }
  ]...)

  pubsub_agent = "serviceAccount:service-${var.project_number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}

resource "google_pubsub_topic" "this" {
  for_each = toset(local.topics)

  project                    = var.project_id
  name                       = "${var.prefix}${each.key}"
  message_retention_duration = "604800s"
  labels                     = var.labels

  message_storage_policy {
    allowed_persistence_regions = [var.region]
  }
}

resource "google_pubsub_topic" "dlq" {
  for_each = local.subscriptions

  project                    = var.project_id
  name                       = "${var.prefix}dlq.${each.key}"
  message_retention_duration = "604800s"
  labels                     = var.labels

  message_storage_policy {
    allowed_persistence_regions = [var.region]
  }
}

resource "google_pubsub_subscription" "this" {
  for_each = local.subscriptions

  project                    = var.project_id
  name                       = "${var.prefix}${each.key}"
  topic                      = google_pubsub_topic.this[each.value.topic].id
  ack_deadline_seconds       = each.value.ack
  message_retention_duration = "604800s"
  labels                     = var.labels

  retry_policy {
    minimum_backoff = "10s"
    maximum_backoff = "600s"
  }

  dead_letter_policy {
    dead_letter_topic     = google_pubsub_topic.dlq[each.key].id
    max_delivery_attempts = each.value.attempts
  }

  expiration_policy {
    ttl = "" # never expire
  }
}

# dlq-handler reads every dead-letter topic (no dead-letter policy of its own: it records and
# acknowledges; a crash just redelivers).
resource "google_pubsub_subscription" "dlq" {
  for_each = local.subscriptions

  project                    = var.project_id
  name                       = "${var.prefix}dlq-${each.key}"
  topic                      = google_pubsub_topic.dlq[each.key].id
  ack_deadline_seconds       = 60
  message_retention_duration = "604800s"
  labels                     = var.labels

  expiration_policy {
    ttl = ""
  }
}

# ---- IAM ----

resource "google_pubsub_topic_iam_member" "publisher" {
  for_each = local.publisher_bindings

  project = var.project_id
  topic   = google_pubsub_topic.this[each.value.topic].name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:${var.workloads[each.value.workload]}"
}

resource "google_pubsub_subscription_iam_member" "subscriber" {
  for_each = local.subscriptions

  project      = var.project_id
  subscription = google_pubsub_subscription.this[each.key].name
  role         = "roles/pubsub.subscriber"
  member       = "serviceAccount:${var.workloads[each.value.consumer]}"
}

resource "google_pubsub_subscription_iam_member" "dlq_subscriber" {
  for_each = local.subscriptions

  project      = var.project_id
  subscription = google_pubsub_subscription.dlq[each.key].name
  role         = "roles/pubsub.subscriber"
  member       = "serviceAccount:${var.workloads["dlq"]}"
}

# The dlq-handler redrives a TEMPORARY failure by publishing it back to its source topic.
resource "google_pubsub_topic_iam_member" "dlq_redrive" {
  for_each = toset(local.topics)

  project = var.project_id
  topic   = google_pubsub_topic.this[each.key].name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:${var.workloads["dlq"]}"
}

# Pub/Sub service agent: publish to the dead-letter topics, acknowledge on the sources.
resource "google_pubsub_topic_iam_member" "agent_dlq_publisher" {
  for_each = local.subscriptions

  project = var.project_id
  topic   = google_pubsub_topic.dlq[each.key].name
  role    = "roles/pubsub.publisher"
  member  = local.pubsub_agent
}

resource "google_pubsub_subscription_iam_member" "agent_source_subscriber" {
  for_each = local.subscriptions

  project      = var.project_id
  subscription = google_pubsub_subscription.this[each.key].name
  role         = "roles/pubsub.subscriber"
  member       = local.pubsub_agent
}

# KEDA reads the backlog of the subscriptions it scales on (subscriptionSize metric).
resource "google_pubsub_subscription_iam_member" "keda_viewer" {
  for_each = merge(local.subscriptions, { for k, v in local.subscriptions : "dlq-${k}" => v })

  project      = var.project_id
  subscription = startswith(each.key, "dlq-") ? google_pubsub_subscription.dlq[trimprefix(each.key, "dlq-")].name : google_pubsub_subscription.this[each.key].name
  role         = "roles/pubsub.viewer"
  member       = "serviceAccount:${var.workloads["keda"]}"
}
