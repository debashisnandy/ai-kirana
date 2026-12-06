variable "project_id" {
  description = "Google Cloud project id, e.g. galla-demo-123."
  type        = string
}

variable "region" {
  description = "Region of the job, e.g. asia-south1."
  type        = string
}

variable "prefix" {
  description = "Name prefix: \"galla-\" for production, \"galla-stg-\" for staging."
  type        = string
  default     = "galla-"
}

variable "topic_id" {
  description = "Full id of the day.close topic (projects/P/topics/day.close)."
  type        = string
}

variable "schedule" {
  description = "Cron schedule in Asia/Kolkata, e.g. 5 0 * * * (00:05 every day)."
  type        = string
  default     = "5 0 * * *"
}
