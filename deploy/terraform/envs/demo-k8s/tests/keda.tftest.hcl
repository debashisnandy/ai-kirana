# Offline test of the KEDA release (Google and Helm providers mocked).

mock_provider "google" {
  mock_data "google_container_cluster" {
    defaults = {
      control_plane_endpoints_config = [{
        dns_endpoint_config = [{ endpoint = "gke-abc.asia-south1.gke.goog", allow_external_traffic = true, enable_k8s_tokens_via_dns = false, enable_k8s_certs_via_dns = false }]
        ip_endpoints_config = [{ enabled = false }]
      }]
    }
  }
}
mock_provider "helm" {}

variables {
  project_id = "galla-demo-123"
}

run "keda_with_workload_identity" {
  command = apply

  assert {
    condition     = helm_release.keda.version == "2.21.1" && helm_release.keda.namespace == "keda" && helm_release.keda.atomic
    error_message = "pinned chart in namespace keda, rolled back on failure"
  }
  assert {
    condition     = yamldecode(helm_release.keda.values[0]).podIdentity.gcp.gcpIAMServiceAccount == "galla-keda@galla-demo-123.iam.gserviceaccount.com"
    error_message = "KEDA runs as galla-keda (Workload Identity)"
  }
  assert {
    condition     = yamldecode(helm_release.keda.values[0]).serviceAccount.operator.name == "keda-operator"
    error_message = "KSA matches the gke_iam binding [keda/keda-operator]"
  }
}

run "rejects_version_range" {
  command = plan
  variables {
    keda_chart_version = "~2.21"
  }
  expect_failures = [var.keda_chart_version]
}
