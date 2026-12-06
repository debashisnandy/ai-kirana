# Global static IPs for the GKE Ingress (execution-plan P16): one for production, one for
# staging. The hostnames use sslip.io, which resolves <ip>.sslip.io names to that IP, so
# Google-managed certificates work without owning a domain:
#   api.<ip>.sslip.io, app.<ip>.sslip.io, m.<ip>.sslip.io (production);
#   api-staging.<ip>..., app-staging.<ip>..., m-staging.<ip>... (staging).
# With a custom domain (var.domain, e.g. galla-ai.in, whose DNS points at the production IP),
# production also answers on <domain> and www.<domain> (dashboard), m.<domain> (mobile web) and
# api.<domain> (gateway). The sslip.io hosts stay, so a DNS problem never takes the cluster offline.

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
    api            = "api.${local.ip["prod"]}.sslip.io"
    app            = "app.${local.ip["prod"]}.sslip.io"
    api_staging    = "api-staging.${local.ip["staging"]}.sslip.io"
    app_staging    = "app-staging.${local.ip["staging"]}.sslip.io"
    mobile         = "m.${local.ip["prod"]}.sslip.io"
    mobile_staging = "m-staging.${local.ip["staging"]}.sslip.io"
  }
  domain_hosts = var.domain == "" ? null : {
    api    = "api.${var.domain}"
    web    = var.domain
    www    = "www.${var.domain}"
    mobile = "m.${var.domain}"
  }
}
