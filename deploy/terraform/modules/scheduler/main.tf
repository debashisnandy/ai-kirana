# Daily day close (execution-plan P16, ADR-015): at 00:05 IST Cloud Scheduler publishes one
# day.close message with kind "scheduled" for every shop ("*"). record-service closes yesterday
# for each shop that has chunks and publishes day.ready once every chunk is cleaned.
#
# The body is fixed, so its message_id and occurred_at repeat every day. record-service keys a
# scheduled close by the Pub/Sub publish time (shop date of that moment), not by message_id.

locals {
  body = {
    schema_version = 1
    message_id     = "scheduled-day-close"
    shop_id        = "*"
    occurred_at    = "2026-01-01T00:00:00Z"
    kind           = "scheduled"
  }
}

resource "google_cloud_scheduler_job" "day_close" {
  project     = var.project_id
  region      = var.region
  name        = "${var.prefix}day-close"
  description = "Close yesterday for every shop (backend internal/events.DayClose, kind scheduled)."
  schedule    = var.schedule
  time_zone   = "Asia/Kolkata"

  retry_config {
    retry_count          = 3
    min_backoff_duration = "60s"
  }

  pubsub_target {
    topic_name = var.topic_id
    data       = base64encode(jsonencode(local.body))
    attributes = { kind = "scheduled" }
  }
}
