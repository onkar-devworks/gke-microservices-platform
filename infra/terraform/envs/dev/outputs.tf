output "cluster_name" {
  description = "GKE cluster name."
  value       = module.gke.name
}

output "cluster_location" {
  description = "GKE cluster zone."
  value       = module.gke.location
}

output "get_credentials" {
  description = "Command to configure kubectl."
  value       = "gcloud container clusters get-credentials ${module.gke.name} --zone ${module.gke.location} --project ${var.project_id}"
}

output "registry_url" {
  description = "Artifact Registry URL (Helm image.registry)."
  value       = module.registry.url
}

output "ingress_ip" {
  description = "Reserved global IP of the load balancer."
  value       = google_compute_global_address.ingress.address
}

output "ingress_ip_name" {
  description = "Helm gateway.staticIPName."
  value       = google_compute_global_address.ingress.name
}

output "hostname" {
  description = "Public hostname (Helm gateway.hostname)."
  value       = local.hostname
}

output "ssl_certificate_name" {
  description = "Helm gateway.tls.preSharedCert."
  value       = google_compute_managed_ssl_certificate.app.name
}

output "export_bucket" {
  description = "Helm worker.exportBucket."
  value       = module.app_iam.bucket_name
}

output "workload_identity_provider" {
  description = "GitHub variable GCP_WORKLOAD_IDENTITY_PROVIDER."
  value       = module.github_oidc.workload_identity_provider
}

output "deployer_service_account" {
  description = "GitHub variable GCP_DEPLOYER_SA."
  value       = module.github_oidc.deployer_email
}

output "redis_host" {
  description = "Memorystore host when enabled."
  value       = var.enable_memorystore ? module.memorystore[0].host : null
}

output "helm_values" {
  description = "Ready-to-use Helm overrides for this environment."
  value       = <<-EOT
    image:
      registry: ${module.registry.url}
    publicBaseURL: https://${local.hostname}
    gateway:
      hostname: ${local.hostname}
      staticIPName: ${google_compute_global_address.ingress.name}
      tls:
        preSharedCert: ${google_compute_managed_ssl_certificate.app.name}
    worker:
      exportBucket: ${module.app_iam.bucket_name}
  EOT
}

output "redis_auth_string" {
  description = "Memorystore AUTH string when enabled. Put it in a Kubernetes Secret."
  value       = var.enable_memorystore ? module.memorystore[0].auth_string : null
  sensitive   = true
}
