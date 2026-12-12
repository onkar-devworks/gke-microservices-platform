mock_provider "google" {
  mock_resource "google_iam_workload_identity_pool" {
    defaults = {
      name = "projects/123/locations/global/workloadIdentityPools/github"
    }
  }
  mock_resource "google_service_account" {
    defaults = {
      email = "gh-deployer@test-project.iam.gserviceaccount.com"
      name  = "projects/test-project/serviceAccounts/gh-deployer@test-project.iam.gserviceaccount.com"
    }
  }
}

variables {
  project_id        = "test-project"
  github_repository = "onkar-devworks/gke-microservices-platform"
}

run "only_this_repo_and_environment" {
  command = apply

  assert {
    condition     = google_iam_workload_identity_pool_provider.github.attribute_condition == "assertion.repository == \"onkar-devworks/gke-microservices-platform\""
    error_message = "provider must reject tokens from other repositories"
  }
  assert {
    condition     = endswith(google_service_account_iam_member.deployer_wif.member, "/subject/repo:onkar-devworks/gke-microservices-platform:environment:production")
    error_message = "only the production environment may impersonate the deployer"
  }
  assert {
    condition     = !contains(keys(google_project_iam_member.deployer), "roles/owner") && !contains(keys(google_project_iam_member.deployer), "roles/editor")
    error_message = "deployer must not have primitive roles"
  }
}
