variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "github_repository" {
  description = "OWNER/REPO allowed to authenticate."
  type        = string
}

variable "github_environment" {
  description = "GitHub environment whose jobs may deploy."
  type        = string
  default     = "production"
}

variable "pool_id" {
  description = "Workload Identity Pool ID."
  type        = string
  default     = "github"
}

variable "deployer_account_id" {
  description = "Service account ID for the deployer."
  type        = string
  default     = "gh-deployer"
}
