output "topics" {
  description = "Topic names by event name, e.g. { \"audio.uploaded\" = \"stg-audio.uploaded\" }."
  value       = { for k, t in google_pubsub_topic.this : k => t.name }
}

output "subscriptions" {
  description = "Subscription names by consumer subscription."
  value       = { for k, s in google_pubsub_subscription.this : k => s.name }
}

output "dlq_subscriptions" {
  description = "Dead-letter subscriptions read by the dlq-handler."
  value       = { for k, s in google_pubsub_subscription.dlq : k => s.name }
}

output "day_close_topic_id" {
  description = "Full id of the day.close topic, for Cloud Scheduler."
  value       = google_pubsub_topic.this["day.close"].id
}
