# P5 QA helper module (AE-N12): replaces or deletes the agent archive between two applies of the
# same state, run as `run { module { source = "./tests/qa_corrupt" } }` in a scratch copy only.
variable "mode" {
  description = "garbage or delete"
  type        = string
}

resource "terraform_data" "corrupt" {
  input = var.mode
  provisioner "local-exec" {
    command = var.mode == "delete" ? "rm -f .build/galla-agent-source.tar.gz" : "printf 'qa-p5-garbage' > .build/galla-agent-source.tar.gz"
  }
}
