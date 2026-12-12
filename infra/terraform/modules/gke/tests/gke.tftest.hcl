# Module-level assertions on the planned cluster and node pool.
mock_provider "google" {
  mock_resource "google_service_account" {
    defaults = {
      email = "snip-nodes@test-project.iam.gserviceaccount.com"
    }
  }
}

variables {
  project_id          = "test-project"
  name                = "snip"
  location            = "us-central1-a"
  network_id          = "projects/test-project/global/networks/snip"
  subnet_id           = "projects/test-project/regions/us-central1/subnetworks/snip-us-central1"
  pods_range_name     = "pods"
  services_range_name = "services"
  master_authorized_networks = [
    { cidr_block = "203.0.113.10/32", display_name = "laptop" },
  ]
}

run "hardening" {
  command = plan

  assert {
    condition     = google_container_cluster.this.private_cluster_config[0].enable_private_nodes
    error_message = "nodes must not have public IPs"
  }
  assert {
    condition     = length(google_container_cluster.this.master_authorized_networks_config[0].cidr_blocks) == 1
    error_message = "control plane must be restricted to authorized networks"
  }
  assert {
    condition     = google_container_cluster.this.workload_identity_config[0].workload_pool == "test-project.svc.id.goog"
    error_message = "Workload Identity must be enabled"
  }
  assert {
    condition     = google_container_cluster.this.datapath_provider == "ADVANCED_DATAPATH"
    error_message = "Dataplane V2 is required for NetworkPolicy enforcement"
  }
  assert {
    condition     = google_container_node_pool.default.node_config[0].workload_metadata_config[0].mode == "GKE_METADATA"
    error_message = "pods must use the GKE metadata server, not node credentials"
  }
  assert {
    condition     = google_container_node_pool.default.node_config[0].shielded_instance_config[0].enable_secure_boot
    error_message = "nodes must use Secure Boot"
  }
  assert {
    condition     = google_container_node_pool.default.node_config[0].spot
    error_message = "dev nodes should be Spot by default"
  }
  assert {
    condition     = !contains(keys(google_project_iam_member.nodes), "roles/editor")
    error_message = "node service account must not be Editor"
  }
}
