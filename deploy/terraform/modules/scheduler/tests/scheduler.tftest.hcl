# Offline tests of the day-close schedule (Google provider mocked).

mock_provider "google" {}

variables {
  project_id = "galla-demo-123"
  region     = "asia-south1"
  topic_id   = "projects/galla-demo-123/topics/day.close"
}

run "daily_at_five_past_midnight_ist" {
  command = apply

  assert {
    condition     = google_cloud_scheduler_job.day_close.schedule == "5 0 * * *" && google_cloud_scheduler_job.day_close.time_zone == "Asia/Kolkata"
    error_message = "00:05 every day, India time"
  }
  assert {
    condition     = jsondecode(base64decode(google_cloud_scheduler_job.day_close.pubsub_target[0].data)).kind == "scheduled" && jsondecode(base64decode(google_cloud_scheduler_job.day_close.pubsub_target[0].data)).shop_id == "*"
    error_message = "a scheduled close for every shop (events.DayClose)"
  }
  assert {
    condition     = jsondecode(base64decode(google_cloud_scheduler_job.day_close.pubsub_target[0].data)).schema_version == 1
    error_message = "schema version 1"
  }
  assert {
    condition     = google_cloud_scheduler_job.day_close.pubsub_target[0].topic_name == "projects/galla-demo-123/topics/day.close"
    error_message = "publishes to day.close"
  }
}
