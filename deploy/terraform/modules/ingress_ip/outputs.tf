output "address_names" {
  description = "Static address names by environment, for the Ingress annotation kubernetes.io/ingress.global-static-ip-name."
  value       = { for k, a in google_compute_global_address.this : k => a.name }
}

output "addresses" {
  description = "IPv4 addresses by environment."
  value       = local.ip
}

output "hosts" {
  description = "sslip.io hostnames: api, app, api_staging, app_staging."
  value       = local.hosts
}
