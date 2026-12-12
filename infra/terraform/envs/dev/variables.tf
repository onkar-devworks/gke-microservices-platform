variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "region" {
  description = "Region for regional resources."
  type        = string
  default     = "us-central1"
}

variable "zone" {
  description = "Zone for the (zonal) GKE cluster."
  type        = string
  default     = "us-central1-a"
}

variable "name" {
  description = "Name prefix for everything."
  type        = string
  default     = "snip"
}

variable "github_repository" {
  description = "OWNER/REPO that may deploy via GitHub Actions."
  type        = string
  default     = "onkar-devworks/gke-microservices-platform"
}

variable "master_authorized_networks" {
  description = "CIDRs allowed to reach the Kubernetes API. Use your public IP /32."
  type = list(object({
    cidr_block   = string
    display_name = string
  }))
}

variable "domain" {
  description = "Hostname for the app. Empty = <ip>.sslip.io, so TLS works without owning a domain."
  type        = string
  default     = ""
}

variable "app_namespace" {
  description = "Kubernetes namespace the Helm release goes into."
  type        = string
  default     = "snip"
}

variable "enable_memorystore" {
  description = "Create a Memorystore Redis instance (about $35/month) instead of in-cluster Redis."
  type        = bool
  default     = false
}

variable "spot_nodes" {
  description = "Use Spot VMs for the node pool."
  type        = bool
  default     = true
}

variable "billing_account" {
  description = "Billing account ID for a budget alert. Empty = no budget."
  type        = string
  default     = ""
}

variable "monthly_budget_usd" {
  description = "Budget amount for the alert."
  type        = number
  default     = 20
}
