# GKE screenshots: checklist

Captured while following the [step-by-step guide](../../../README.md#deploy-to-gke-step-by-step) on a real GCP project.
Save each one here using the file name shown. Crop out or blur the project ID and billing account if you prefer.

| # | File | What to capture | Where |
|---|---|---|---|
| 1 | `g01-terraform-apply.png` | End of `terraform apply` ("Apply complete! Resources: N added") plus `terraform output` (hide `helm_values` if long) | Terminal, step 2 |
| 2 | `g02-gke-cluster-details.png` | Cluster details page: Private cluster, Dataplane V2, Workload Identity, Gateway API, Release channel | Console → Kubernetes Engine → Clusters → snip → Details |
| 3 | `g03-node-pool-spot.png` | Node pool showing Spot VMs, autoscaling 1–3, the node service account | Clusters → snip → Nodes → default |
| 4 | `g04-kubectl-nodes-pods.png` | `kubectl get nodes -o wide` (no EXTERNAL-IP) and `kubectl -n snip get pods,hpa,gateway` | Terminal, steps 3 and 5 |
| 5 | `g05-artifact-registry.png` | The `snip` repository with `api`, `web`, `worker` images and SHA tags | Console → Artifact Registry |
| 6 | `g06-gateway-lb.png` | Load balancer created by the Gateway: frontends (HTTP + HTTPS), backends healthy | Network services → Load balancing → the `gkegw1-…` LB |
| 7 | `g07-certificate-active.png` | Managed certificate `snip-cert` status ACTIVE | Certificate Manager → Classic certificates (or the LB frontend) |
| 8 | `g08-app-https.png` | Browser on `https://<ip>.sslip.io` showing the padlock and the Snip UI | Browser, step 6 |
| 9 | `g09-hpa-gke.png` | `kubectl -n snip get hpa` during `scripts/load-test.sh 300 40` (and new nodes, if the cluster autoscaler added one) | Terminal, step 7 |
| 10 | `g10-cloud-logging.png` | Logs Explorer with the query from the README, showing parsed JSON severity and `route` | Logging → Logs Explorer |
| 11 | `g11-managed-prometheus.png` | Metrics Explorer, PromQL `sum by (route) (rate(snip_http_requests_total{namespace="snip"}[1m]))` chart | Monitoring → Metrics Explorer → PromQL |
| 12 | `g12-gcs-export.png` | `gcloud storage ls gs://…-snip-exports/daily/` or the bucket in the console (proves Workload Identity) | Terminal or Cloud Storage |
| 13 | `g13-github-actions-deploy.png` | A green `deploy-gke` run with its job summary | GitHub → Actions |
| 14 | `g14-wif-provider.png` | Workload Identity Pool `github` with its attribute condition | IAM & Admin → Workload Identity Federation |
| 15 | `g15-terraform-destroy.png` | `Destroy complete!` | Terminal, step 9 |
