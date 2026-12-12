variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "name" {
  description = "Cluster name."
  type        = string
}

variable "location" {
  description = "Zone (zonal cluster, cheapest; covered by the GKE free tier) or region (regional, HA control plane)."
  type        = string
}

variable "network_id" {
  description = "VPC ID."
  type        = string
}

variable "subnet_id" {
  description = "Node subnet ID."
  type        = string
}

variable "pods_range_name" {
  description = "Secondary range name for pods."
  type        = string
}

variable "services_range_name" {
  description = "Secondary range name for services."
  type        = string
}

variable "master_ipv4_cidr_block" {
  description = "/28 for the control plane's private endpoint. Must not overlap the VPC."
  type        = string
  default     = "172.16.0.0/28"
}

variable "master_authorized_networks" {
  description = "CIDRs allowed to reach the Kubernetes API (your IP, CI runners)."
  type = list(object({
    cidr_block   = string
    display_name = string
  }))
}

variable "release_channel" {
  description = "GKE release channel."
  type        = string
  default     = "REGULAR"
}

variable "machine_type" {
  description = "Node machine type."
  type        = string
  default     = "e2-standard-2"
}

variable "spot" {
  description = "Use Spot VMs (60-90% cheaper, can be preempted; fine for stateless pods with PDBs)."
  type        = bool
  default     = true
}

variable "min_nodes" {
  description = "Minimum nodes in the pool."
  type        = number
  default     = 1
}

variable "max_nodes" {
  description = "Maximum nodes in the pool (cluster autoscaler)."
  type        = number
  default     = 3
}

variable "deletion_protection" {
  description = "Block terraform destroy of the cluster. Keep false for a demo you tear down."
  type        = bool
  default     = false
}

variable "labels" {
  description = "Labels applied to the cluster and nodes."
  type        = map(string)
  default     = {}
}
