output "workload_identity_provider" {
  description = "Value for the GCP_WORKLOAD_IDENTITY_PROVIDER GitHub variable."
  value       = google_iam_workload_identity_pool_provider.github.name
}

output "deployer_email" {
  description = "Value for the GCP_DEPLOYER_SA GitHub variable."
  value       = google_service_account.deployer.email
}

output "deployer_member" {
  description = "IAM member string for the deployer."
  value       = "serviceAccount:${google_service_account.deployer.email}"
}
