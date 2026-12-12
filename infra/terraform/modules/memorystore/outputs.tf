output "host" {
  description = "Redis host (Helm value redis.host)."
  value       = google_redis_instance.this.host
}

output "auth_string" {
  description = "Redis AUTH string. Store it in a Kubernetes Secret."
  value       = google_redis_instance.this.auth_string
  sensitive   = true
}
