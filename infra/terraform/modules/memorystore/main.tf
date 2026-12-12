# Optional managed Redis. Off by default to keep the demo cheap; the chart
# runs Redis in-cluster unless redis.mode=external.
resource "google_redis_instance" "this" {
  project            = var.project_id
  name               = var.name
  region             = var.region
  tier               = "BASIC"
  memory_size_gb     = 1
  redis_version      = "REDIS_7_2"
  authorized_network = var.network_id
  connect_mode       = "DIRECT_PEERING"
  auth_enabled       = true
  labels             = var.labels
}
