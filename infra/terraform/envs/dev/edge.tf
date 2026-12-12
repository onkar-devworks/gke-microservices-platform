# Public entry point: a reserved global IP and a Google-managed TLS
# certificate. The Gateway in the Helm chart refers to both by name.

resource "google_compute_global_address" "ingress" {
  project = var.project_id
  name    = "${var.name}-ingress-ip"

  depends_on = [google_project_service.apis]
}

locals {
  # sslip.io resolves 34-1-2-3.sslip.io to 34.1.2.3, so a real certificate can
  # be issued without buying a domain.
  hostname = var.domain != "" ? var.domain : "${replace(google_compute_global_address.ingress.address, ".", "-")}.sslip.io"
}

resource "google_compute_managed_ssl_certificate" "app" {
  project = var.project_id
  name    = "${var.name}-cert"

  managed {
    domains = [local.hostname]
  }

  lifecycle {
    create_before_destroy = true
  }
}
