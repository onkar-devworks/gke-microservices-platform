# Workload Identity for the app: IAM is granted straight to the Kubernetes
# service account principal (Workload Identity Federation for GKE), so there
# is no Google service account to impersonate and no key to leak.

data "google_project" "this" {
  project_id = var.project_id
}

resource "google_storage_bucket" "exports" {
  project                     = var.project_id
  name                        = var.bucket_name
  location                    = var.region
  storage_class               = "STANDARD"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = var.force_destroy
  labels                      = var.labels

  lifecycle_rule {
    condition {
      age = 90
    }
    action {
      type = "Delete"
    }
  }
}

locals {
  ksa_principal = "principal://iam.googleapis.com/projects/${data.google_project.this.number}/locations/global/workloadIdentityPools/${var.project_id}.svc.id.goog/subject/ns/${var.namespace}/sa/${var.worker_ksa}"
}

# objectUser = create + overwrite + read objects in this bucket only.
resource "google_storage_bucket_iam_member" "worker" {
  bucket = google_storage_bucket.exports.name
  role   = "roles/storage.objectUser"
  member = local.ksa_principal
}
