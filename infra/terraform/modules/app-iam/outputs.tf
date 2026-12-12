output "bucket_name" {
  description = "Export bucket name (Helm value worker.exportBucket)."
  value       = google_storage_bucket.exports.name
}

output "worker_principal" {
  description = "IAM principal of the worker's Kubernetes service account."
  value       = local.ksa_principal
}
