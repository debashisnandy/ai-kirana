# Offline tests of the Pub/Sub layout (Google provider mocked).

mock_provider "google" {}

variables {
  project_id     = "galla-demo-123"
  project_number = "745541647796"
  region         = "asia-south1"
  workloads = {
    gateway    = "galla-gw@galla-demo-123.iam.gserviceaccount.com"
    voice      = "galla-voice@galla-demo-123.iam.gserviceaccount.com"
    transcript = "galla-transcript@galla-demo-123.iam.gserviceaccount.com"
    analysis   = "galla-analysis@galla-demo-123.iam.gserviceaccount.com"
    record     = "galla-record@galla-demo-123.iam.gserviceaccount.com"
    dlq        = "galla-dlq@galla-demo-123.iam.gserviceaccount.com"
    keda       = "galla-keda@galla-demo-123.iam.gserviceaccount.com"
  }
}

run "every_subscription_dead_letters_after_five_attempts" {
  command = apply

  assert {
    condition     = length(google_pubsub_topic.this) == 6 && length(google_pubsub_subscription.this) == 7
    error_message = "6 topics, 7 consumer subscriptions"
  }
  assert {
    condition     = alltrue([for k, s in google_pubsub_subscription.this : s.dead_letter_policy[0].max_delivery_attempts == (k == "record-day" ? 12 : 5) && s.dead_letter_policy[0].dead_letter_topic == google_pubsub_topic.dlq[k].id])
    error_message = "every subscription dead-letters to dlq.<subscription> after 5 attempts; record-day (held up to 30 min by record-service) after 12"
  }
  assert {
    condition     = alltrue([for s in google_pubsub_subscription.this : s.retry_policy[0].minimum_backoff == "10s" && s.retry_policy[0].maximum_backoff == "600s"])
    error_message = "retry backoff 10-600 s"
  }
  assert {
    condition     = google_pubsub_subscription.this["voice"].ack_deadline_seconds == 600
    error_message = "voice ack deadline 600 s (audio cleanup and transcription)"
  }
  assert {
    condition     = alltrue([for t in google_pubsub_topic.this : toset(t.message_storage_policy[0].allowed_persistence_regions) == toset(["asia-south1"])])
    error_message = "messages stored only in Mumbai"
  }
  assert {
    condition     = alltrue([for k, m in google_pubsub_topic_iam_member.agent_dlq_publisher : m.member == "serviceAccount:service-745541647796@gcp-sa-pubsub.iam.gserviceaccount.com"]) && length(google_pubsub_topic_iam_member.agent_dlq_publisher) == 7 && length(google_pubsub_subscription_iam_member.agent_source_subscriber) == 7
    error_message = "the Pub/Sub service agent can dead-letter every subscription"
  }
  assert {
    condition     = google_pubsub_subscription_iam_member.subscriber["voice"].member == "serviceAccount:galla-voice@galla-demo-123.iam.gserviceaccount.com" && google_pubsub_subscription_iam_member.subscriber["record"].member == "serviceAccount:galla-record@galla-demo-123.iam.gserviceaccount.com"
    error_message = "each subscription is read by its own consumer"
  }
  assert {
    condition     = toset(keys(google_pubsub_topic_iam_member.publisher)) == toset(["audio.uploaded/gateway", "transcript.ready/voice", "transcript.cleaned/transcript", "day.close/gateway", "day.ready/record", "analysis.ready/analysis"])
    error_message = "each topic has exactly its documented publisher"
  }
  assert {
    condition     = alltrue([for m in google_pubsub_subscription_iam_member.keda_viewer : m.role == "roles/pubsub.viewer"])
    error_message = "KEDA only views subscriptions"
  }
  assert {
    condition     = output.topics["audio.uploaded"] == "audio.uploaded"
    error_message = "production names have no prefix"
  }
}

run "staging_prefix" {
  command = apply
  variables {
    prefix = "stg-"
  }

  assert {
    condition     = output.topics["day.close"] == "stg-day.close" && output.subscriptions["voice"] == "stg-voice" && google_pubsub_topic.dlq["voice"].name == "stg-dlq.voice"
    error_message = "staging prefix on every name"
  }
}

run "rejects_unknown_prefix" {
  command = plan
  variables {
    prefix = "dev-"
  }
  expect_failures = [var.prefix]
}
