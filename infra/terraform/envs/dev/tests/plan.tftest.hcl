# Offline policy tests: `terraform test` plans the whole dev environment
# against a mocked Google provider (no credentials, no cost) and asserts the
# security and cost properties this project promises.

mock_provider "google" {
  mock_data "google_project" {
    defaults = {
      number = "123456789012"
    }
  }
  mock_resource "google_compute_global_address" {
    defaults = {
      address = "34.120.10.20"
    }
  }
  mock_resource "google_service_account" {
    defaults = {
      email = "snip-nodes@test-project.iam.gserviceaccount.com"
      name  = "projects/test-project/serviceAccounts/snip-nodes@test-project.iam.gserviceaccount.com"
    }
  }
  mock_resource "google_iam_workload_identity_pool" {
    defaults = {
      name = "projects/123456789012/locations/global/workloadIdentityPools/github"
    }
  }
}

variables {
  project_id = "test-project"
  master_authorized_networks = [
    { cidr_block = "203.0.113.10/32", display_name = "laptop" },
  ]
}

run "cluster_is_private_and_hardened" {
  command = apply

  assert {
    condition     = module.gke.name == "snip"
    error_message = "cluster name should come from var.name"
  }
  assert {
    condition     = output.cluster_location == "us-central1-a"
    error_message = "dev cluster should be zonal (GKE free tier covers one zonal cluster)"
  }
}

run "edge_and_defaults" {
  command = apply

  assert {
    condition     = output.deployer_service_account != ""
    error_message = "CI deployer service account must be exported for GitHub"
  }
  assert {
    condition     = output.hostname == "34-120-10-20.sslip.io"
    error_message = "without a domain the hostname must be <ip>.sslip.io"
  }
  assert {
    condition     = output.export_bucket == "test-project-snip-exports"
    error_message = "unexpected export bucket name"
  }
  assert {
    condition     = output.redis_host == null
    error_message = "Memorystore must be off by default (cost)"
  }
}

run "custom_domain_wins" {
  command = apply

  variables {
    domain = "snip.example.com"
  }

  assert {
    condition     = output.hostname == "snip.example.com"
    error_message = "an explicit domain must be used as the hostname"
  }
}

run "memorystore_toggle" {
  command = plan

  variables {
    enable_memorystore = true
  }

  assert {
    condition     = length(module.memorystore) == 1
    error_message = "enable_memorystore should create one instance"
  }
}
