# GKE track wiring (P16), offline with the Google provider mocked. gke_enabled = false must leave
# the Cloud Run demo exactly as before; true adds the cluster, Cloud SQL, Pub/Sub and the pipeline.

mock_provider "google" {
  mock_resource "google_service_account" {
    defaults = {
      email = "sa@galla-demo-123.iam.gserviceaccount.com"
      id    = "projects/galla-demo-123/serviceAccounts/sa@galla-demo-123.iam.gserviceaccount.com"
      name  = "projects/galla-demo-123/serviceAccounts/sa@galla-demo-123.iam.gserviceaccount.com"
    }
  }
  mock_resource "google_compute_network" {
    defaults = {
      id = "projects/galla-demo-123/global/networks/galla-vpc"
    }
  }
  mock_resource "google_compute_subnetwork" {
    defaults = {
      id = "projects/galla-demo-123/regions/asia-south1/subnetworks/galla-gke"
    }
  }
  mock_resource "google_container_cluster" {
    defaults = {
      id = "projects/galla-demo-123/locations/asia-south1/clusters/galla"
    }
  }
  mock_resource "google_compute_global_address" {
    defaults = {
      address = "34.120.1.2"
    }
  }
  mock_data "google_project" {
    defaults = {
      number = "745541647796"
    }
  }
}

variables {
  project_id     = "galla-demo-123"
  agent_password = "demo-pass-1234-abcdefgh"
  agent_email    = "agent@example.test"
  shop_id        = "shop-test-1"
}

run "off_by_default" {
  command = plan

  assert {
    condition     = length(module.gke) == 0 && length(module.cloudsql) == 0 && length(module.pubsub) == 0 && length(google_project_service.gke) == 0
    error_message = "nothing of the GKE track exists without gke_enabled"
  }
  assert {
    condition     = output.gke_cluster == null && output.gke_hosts == null
    error_message = "GKE outputs are null when off"
  }
}

run "gke_enabled_adds_the_track" {
  command = apply
  variables {
    gke_enabled = true
  }

  assert {
    condition     = length(module.gke) == 1 && length(module.cloudsql) == 1 && length(module.clouddeploy) == 1
    error_message = "cluster, database and pipeline"
  }
  assert {
    condition     = toset(keys(module.pubsub)) == toset(["prod", "staging"]) && output.pubsub_topics["staging"]["day.close"] == "stg-day.close"
    error_message = "Pub/Sub for production and staging (stg- prefix)"
  }
  assert {
    condition     = toset(keys(module.scheduler)) == toset(["prod", "staging"])
    error_message = "a day close per environment"
  }
  assert {
    condition     = contains(keys(google_project_service.gke), "generativelanguage.googleapis.com") && contains(keys(google_project_service.gke), "container.googleapis.com")
    error_message = "GKE and Decisions APIs enabled"
  }
  assert {
    condition     = alltrue([for s in google_project_service.gke : s.disable_on_destroy == false])
    error_message = "APIs stay on when the track is removed"
  }
  assert {
    condition     = contains(module.identity_platform.authorized_domains, "app.34.120.1.2.sslip.io")
    error_message = "the GKE dashboard host may sign in"
  }
  assert {
    condition     = output.gke_hosts.api == "api.34.120.1.2.sslip.io"
    error_message = "sslip.io hosts exported"
  }
  assert {
    condition     = contains(module.identity_platform.authorized_domains, "m.34.120.1.2.sslip.io") && output.gke_domain_hosts == null
    error_message = "the mobile web host may sign in; no domain hosts without custom_domain"
  }
  assert {
    condition     = module.gke_secrets[0].decisions_api_key_secret_id == "galla-gemini-decisions-api-key"
    error_message = "Decisions key secret exists (its value is added by make decisions-key)"
  }
  assert {
    condition     = output.cloudsql_connection_name != null
    error_message = "Auth Proxy connection name exported"
  }
}

run "custom_domain_may_sign_in" {
  command = apply
  variables {
    gke_enabled   = true
    custom_domain = "galla-ai.in"
  }

  assert {
    condition     = alltrue([for h in ["galla-ai.in", "www.galla-ai.in", "m.galla-ai.in"] : contains(module.identity_platform.authorized_domains, h)])
    error_message = "dashboard (apex, www) and mobile web on the domain may sign in"
  }
  assert {
    condition     = !contains(module.identity_platform.authorized_domains, "api.galla-ai.in")
    error_message = "the API host runs no sign-in"
  }
  assert {
    condition     = output.gke_domain_hosts.api == "api.galla-ai.in" && contains(module.identity_platform.authorized_domains, "app.34.120.1.2.sslip.io")
    error_message = "domain hosts exported; sslip.io hosts kept"
  }
  assert {
    condition     = local.gke_agent_api_url == "https://api.galla-ai.in"
    error_message = "Agent Engine's GKE endpoint uses the production API custom domain"
  }

}
