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
    condition     = output.hosts.mobile == "m.34.120.1.2.sslip.io" && output.hosts.mobile_staging == "m-staging.34.120.3.4.sslip.io"
    error_message = "mobile web hosts on each IP"
  }
  assert {
    condition     = output.domain_hosts == null
    error_message = "no custom domain hosts without var.domain"
  }
  assert {
    condition     = alltrue([for a in google_compute_global_address.this : a.address_type == "EXTERNAL"])
    error_message = "external global addresses"
  }
}

run "custom_domain_hosts" {
  command = apply
  variables {
    domain = "galla-ai.in"
  }

  assert {
    condition     = output.domain_hosts.web == "galla-ai.in" && output.domain_hosts.www == "www.galla-ai.in"
    error_message = "dashboard on the apex and www"
  }
  assert {
    condition     = output.domain_hosts.api == "api.galla-ai.in" && output.domain_hosts.mobile == "m.galla-ai.in"
    error_message = "gateway and mobile web on the domain"
  }
  assert {
    condition     = output.hosts.app == "app.34.120.1.2.sslip.io"
    error_message = "sslip.io hosts stay next to the domain"
  }
}

run "domain_rejects_a_url" {
  command = plan
  variables {
    domain = "https://galla-ai.in/"
  }
  expect_failures = [var.domain]
}
