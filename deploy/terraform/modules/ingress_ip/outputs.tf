output "address_names" {
  description = "Static address names by environment, for the Ingress annotation kubernetes.io/ingress.global-static-ip-name."
  value       = { for k, a in google_compute_global_address.this : k => a.name }
}

output "addresses" {
  description = "IPv4 addresses by environment."
  value       = local.ip
}

output "hosts" {
  description = "sslip.io hostnames: api, app, mobile (production); api_staging, app_staging, mobile_staging."
  value       = local.hosts
}

output "domain_hosts" {
  description = "Production hosts on the custom domain: api, web (the apex), www, mobile; null without var.domain."
  value       = local.domain_hosts
}
