# Offline tests of the static IPs and hostnames (Google provider mocked).

mock_provider "google" {
  override_resource {
    target = google_compute_global_address.this["prod"]
    values = { address = "34.120.1.2" }
  }
  override_resource {
    target = google_compute_global_address.this["staging"]
    values = { address = "34.120.3.4" }
  }
}

variables {
  project_id = "galla-demo-123"
}

run "sslip_hosts" {
  command = apply

  assert {
    condition     = output.hosts.api == "api.34.120.1.2.sslip.io" && output.hosts.app == "app.34.120.1.2.sslip.io"
    error_message = "production hosts on the prod IP"
  }
  assert {
    condition     = output.hosts.app_staging == "app-staging.34.120.3.4.sslip.io" && output.hosts.api_staging == "api-staging.34.120.3.4.sslip.io"
    error_message = "staging hosts on the staging IP"
  }
  assert {
    condition     = alltrue([for a in google_compute_global_address.this : a.address_type == "EXTERNAL"])
    error_message = "external global addresses"
  }
}
