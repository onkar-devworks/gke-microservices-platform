variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "region" {
  description = "Repository location."
  type        = string
}

variable "name" {
  description = "Repository ID."
  type        = string
}

variable "reader_members" {
  description = "IAM members that can pull, keyed by a static name (keys must be known at plan time)."
  type        = map(string)
  default     = {}
}

variable "writer_members" {
  description = "IAM members that can push, keyed by a static name."
  type        = map(string)
  default     = {}
}

variable "labels" {
  description = "Labels."
  type        = map(string)
  default     = {}
}
