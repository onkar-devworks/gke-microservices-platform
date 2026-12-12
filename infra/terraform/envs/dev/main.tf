locals {
  apis = [
    "artifactregistry.googleapis.com",
    "billingbudgets.googleapis.com",
    "compute.googleapis.com",
    "container.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "logging.googleapis.com",
    "monitoring.googleapis.com",
    "redis.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ]
}

resource "google_project_service" "apis" {
  for_each           = toset(local.apis)
  project            = var.project_id
  service            = each.value
  disable_on_destroy = false
}

module "network" {
  source     = "../../modules/network"
  project_id = var.project_id
  name       = var.name
  region     = var.region

  depends_on = [google_project_service.apis]
}

module "gke" {
  source                     = "../../modules/gke"
  project_id                 = var.project_id
  name                       = var.name
  location                   = var.zone
  network_id                 = module.network.network_id
  subnet_id                  = module.network.subnet_id
  pods_range_name            = module.network.pods_range_name
  services_range_name        = module.network.services_range_name
  master_authorized_networks = var.master_authorized_networks
  spot                       = var.spot_nodes
  labels                     = { app = "snip", environment = "dev" }
}

module "github_oidc" {
  source            = "../../modules/github-oidc"
  project_id        = var.project_id
  github_repository = var.github_repository

  depends_on = [google_project_service.apis]
}

module "registry" {
  source     = "../../modules/artifact-registry"
  project_id = var.project_id
  region     = var.region
  name       = var.name
  reader_members = {
    gke_nodes = "serviceAccount:${module.gke.node_service_account}"
  }
  writer_members = {
    github_deployer = module.github_oidc.deployer_member
  }

  depends_on = [google_project_service.apis]
}

module "app_iam" {
  source      = "../../modules/app-iam"
  project_id  = var.project_id
  region      = var.region
  bucket_name = "${var.project_id}-${var.name}-exports"
  namespace   = var.app_namespace
  worker_ksa  = "${var.name}-worker"

  # The workload pool only exists once the cluster does.
  depends_on = [module.gke]
}

module "memorystore" {
  count      = var.enable_memorystore ? 1 : 0
  source     = "../../modules/memorystore"
  project_id = var.project_id
  name       = "${var.name}-redis"
  region     = var.region
  network_id = module.network.network_id

  depends_on = [google_project_service.apis]
}
