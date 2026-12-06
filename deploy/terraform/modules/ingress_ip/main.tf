# Global static IPs for the GKE Ingress (execution-plan P16): one for production, one for
# staging. The hostnames use sslip.io, which resolves <ip>.sslip.io names to that IP, so
# Google-managed certificates work without owning a domain:
#   api.<ip>.sslip.io, app.<ip>.sslip.io (production); api-staging.<ip>..., app-staging.<ip>...

resource "google_compute_global_address" "this" {
  for_each = toset(["prod", "staging"])

  project      = var.project_id
  name         = "${var.prefix}-ingress-${each.key}"
  address_type = "EXTERNAL"
  ip_version   = "IPV4"
}

locals {
  ip = { for k, a in google_compute_global_address.this : k => a.address }
  hosts = {
    api         = "api.${local.ip["prod"]}.sslip.io"
    app         = "app.${local.ip["prod"]}.sslip.io"
    api_staging = "api-staging.${local.ip["staging"]}.sslip.io"
    app_staging = "app-staging.${local.ip["staging"]}.sslip.io"
  }
}
