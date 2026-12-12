variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "region" {
  description = "Bucket location."
  type        = string
}

variable "bucket_name" {
  description = "Globally unique bucket name for click snapshots."
  type        = string
}

variable "namespace" {
  description = "Kubernetes namespace of the app."
  type        = string
}

variable "worker_ksa" {
  description = "Kubernetes service account used by the worker."
  type        = string
}

variable "force_destroy" {
  description = "Allow terraform destroy to delete a non-empty bucket."
  type        = bool
  default     = true
}

variable "labels" {
  description = "Labels."
  type        = map(string)
  default     = {}
}
