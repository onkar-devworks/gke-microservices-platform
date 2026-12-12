terraform {
  required_version = ">= 1.9"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # State lives in a versioned GCS bucket created by ../../bootstrap.
  # Configure with: terraform init -backend-config="bucket=<PROJECT_ID>-tfstate"
  backend "gcs" {
    prefix = "snip/dev"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region

  default_labels = {
    app         = "snip"
    environment = "dev"
    managed-by  = "terraform"
  }
}
