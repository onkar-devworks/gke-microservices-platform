# GKE Microservices Platform

[![ci](https://github.com/onkar-devworks/gke-microservices-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/onkar-devworks/gke-microservices-platform/actions/workflows/ci.yml)

A production-style setup for running a small microservices app on **Google Kubernetes Engine**. Everything is code: Terraform builds a private GKE cluster and its surroundings, a Helm chart deploys the app, and GitHub Actions tests, scans and ships it **without a single service account key**.

The app is **Snip**, a URL shortener made of three Go services and Redis. It is small on purpose so the platform work stays the focus.

| Area | What this repo shows |
|---|---|
| Infrastructure as Code | Terraform modules for a custom VPC, Cloud NAT, a private VPC-native GKE cluster, Artifact Registry, Workload Identity, a managed TLS certificate, optional Memorystore and a budget alert. Remote state in GCS. |
| Security | Private nodes, an authorized-networks-only control plane, a least-privilege node service account, Shielded nodes, distroless non-root images, read-only root filesystems, default-deny NetworkPolicies, and Trivy scans in CI |
| Keyless identity | GitHub Actions to GCP via Workload Identity Federation, only from the `production` environment of this repo. Pods to GCS via Workload Identity Federation for GKE. |
| Traffic | Gateway API with a global external Application Load Balancer, a reserved static IP, a Google-managed certificate, an HTTP to HTTPS redirect and container-native load balancing (NEGs) |
| Reliability | Readiness tied to dependencies, graceful shutdown with a `preStop` delay, PodDisruptionBudgets, topology spread, HPA with scale-down stabilisation, `helm upgrade --rollback-on-failure`, and a `helm test` smoke test |
| Observability | JSON logs that Cloud Logging parses natively, Prometheus metrics scraped by Google Cloud Managed Service for Prometheus (`PodMonitoring`), and stream-lag and error metrics for the worker |
| Testing | Go unit tests with the race detector, `kubeconform` schema checks, Terraform `validate` plus `tflint`, Terraform **offline policy tests** with a mocked provider, and a full **kind end-to-end** test in CI that checks NetworkPolicy enforcement |
| Cost | Zonal cluster (covered by the GKE free tier), Spot nodes, autoscaling 1 to 3 nodes, Artifact Registry cleanup policies, a bucket lifecycle and an optional budget alert. See [Cost](#cost). |

> **What was actually run.** The app, chart and every screenshot in [Screenshots](#screenshots-local-run) come from a real run on a local 3-node **kind** cluster (Kubernetes v1.37) on 12 Dec 2026. The Terraform was validated, linted and tested offline against a mocked Google provider. Those offline tests prove structure and policy, not that GCP accepted the config. The GKE deployment follows the [step-by-step guide](#deploy-to-gke-step-by-step) below; GKE screenshots go in [`docs/screenshots/gke/`](docs/screenshots/gke/) once that run is done. Nothing here is a mock-up of the GCP console.

---

## Architecture

```mermaid
flowchart LR
  user((User)) -->|HTTPS| lb["Global external ALB<br/>static IP + Google-managed cert<br/>(GKE Gateway)"]
  subgraph vpc["VPC snip (custom mode, us-central1)"]
    subgraph gke["Private GKE cluster (zonal, Dataplane V2, Spot nodes)"]
      direction LR
      web["web<br/>Go, server-rendered UI"] -->|HTTP| api["api<br/>REST + redirects"]
      api -->|XADD click events| redis[("Redis<br/>in-cluster or Memorystore")]
      worker["worker<br/>consumer group"] -->|XREADGROUP / INCR| redis
    end
    nat["Cloud NAT"]
  end
  lb -->|"/ (NEG)"| web
  lb -->|"/r/*, /api/* (NEG)"| api
  worker -->|Workload Identity, no keys| gcs[("Cloud Storage<br/>daily click snapshots")]
  gke -. logs / metrics .-> ops["Cloud Logging<br/>Managed Prometheus"]
  gke -. image pulls via Private Google Access .-> ar["Artifact Registry"]
  gha["GitHub Actions"] -->|"OIDC to WIF (keyless)"| ar
  gha -->|"helm upgrade via IAM-authenticated DNS endpoint"| gke
```

**Request flow.** `GET /r/{code}` hits `api`. It looks the link up, appends a click event to a Redis stream and returns `302` straight away. The `worker` reads the stream through a consumer group, so you can run several replicas and each event is handled once. It increments counters and acknowledges the batch in one transaction. Events from a crashed worker are reclaimed with `XAUTOCLAIM`. A slow counter can never slow a redirect.

```
.
├── services/                 Go module: api, web, worker, shared internal/ packages, one Dockerfile
├── deploy/
│   ├── helm/snip/            Helm chart (Gateway, HPA, PDB, NetworkPolicy, GKE CRDs, helm test)
│   └── kind/                 kind cluster config, Envoy Gateway class, local values
├── infra/terraform/
│   ├── bootstrap/            one-time state bucket script
│   ├── modules/              network, gke, artifact-registry, github-oidc, app-iam, memorystore
│   └── envs/dev/             root module + offline tests (tests/plan.tftest.hcl)
├── scripts/                  kind-up, deploy-local, load-test
├── .github/workflows/        ci.yml (test, lint, scan, kind e2e), deploy.yml (keyless GKE deploy)
└── docs/screenshots/         evidence from real runs
```

---

## Run it locally (about 10 minutes)

You need Docker, [kind](https://kind.sigs.k8s.io/), kubectl and Helm 3.14 or newer (Helm 4 also works).

```bash
make kind-up        # 3-node kind cluster + Calico (NetworkPolicy) + metrics-server + Envoy Gateway
make deploy-local   # builds 3 images, loads them into kind, helm install, helm test
open http://localhost:8080

make load-test      # in-cluster traffic, then: kubectl -n snip get hpa -w
make test lint tf-check   # the same checks CI runs
make kind-down
```

Locally the same `Gateway` and `HTTPRoute` objects are served by Envoy Gateway instead of the GKE Gateway controller. Calico enforces the NetworkPolicies the way Dataplane V2 does on GKE.

## Screenshots (local run)

All captured from the real kind cluster and real command output. Terminal output was rendered to PNG without being edited.

| | |
|---|---|
| **Web UI through the Gateway** ![](docs/screenshots/01-web-ui-kind.png) | **Cluster and workloads** ![](docs/screenshots/02-cluster-workloads.png) |
| **Gateway API routing and redirect** ![](docs/screenshots/03-gateway-routing.png) | **`helm test` smoke test** ![](docs/screenshots/04-helm-test.png) |
| **NetworkPolicy enforced** (a pod labelled as `web` cannot reach Redis, one labelled as `api` can) ![](docs/screenshots/05-networkpolicy-enforced.png) | **HPA scales api from 1 to 6 pods** under in-cluster load ![](docs/screenshots/06-hpa-scale-out.png) |
| **Async pipeline**: about 93k redirects counted by 4 worker replicas with zero lag, plus JSON logs ![](docs/screenshots/07-async-pipeline-and-logs.png) | **Unit tests and chart validation** ![](docs/screenshots/08-tests-and-chart-validation.png) |
| **Terraform checks**: fmt, validate, tflint, offline policy tests ![](docs/screenshots/09-terraform-checks.png) | |

---

## Deploy to GKE step by step

Expected time is about 45 minutes, most of it waiting for the cluster and the certificate. If you destroy everything the same day, expected cost is under **$2**. See [Cost](#cost).

### 0. Prerequisites

- A GCP project with billing enabled. The free trial credit works.
- Installed: `gcloud`, `terraform` 1.9 or newer, `kubectl`, `helm`, `docker`, plus `gke-gcloud-auth-plugin` (`gcloud components install gke-gcloud-auth-plugin`).
- Your own fork or copy of this repo, if you want the CI/CD part.

```bash
export PROJECT_ID=<your-project-id>
export REGION=us-central1
gcloud auth login
gcloud auth application-default login     # Terraform uses these credentials
gcloud config set project $PROJECT_ID
```

### 1. Bootstrap remote state

```bash
infra/terraform/bootstrap/bootstrap.sh $PROJECT_ID $REGION
# creates gs://$PROJECT_ID-tfstate with versioning
```

### 2. Configure and apply Terraform

```bash
cd infra/terraform/envs/dev
cp terraform.tfvars.example terraform.tfvars
# edit terraform.tfvars:
#   project_id                 = "<your-project-id>"
#   master_authorized_networks = [{ cidr_block = "<your IP>/32", display_name = "me" }]   # curl -s ifconfig.me
#   github_repository          = "<owner>/<repo>"   (only if your fork has another name)

terraform init -backend-config="bucket=${PROJECT_ID}-tfstate"
terraform plan -out tfplan
terraform apply tfplan          # about 10 to 15 minutes, mostly the cluster
terraform output
```

Terraform enables the APIs, then creates the VPC with Cloud NAT, the private cluster and its Spot node pool, Artifact Registry, the GitHub OIDC pool and deployer service account, the export bucket with its Workload Identity binding, a global static IP and a Google-managed certificate for `<ip>.sslip.io`.

> No domain needed: [sslip.io](https://sslip.io) resolves `34-120-10-20.sslip.io` to `34.120.10.20`, so Google can issue a real certificate. To use your own domain, set `domain = "snip.example.com"` and point an A record at `terraform output ingress_ip`.

### 3. Connect kubectl

```bash
$(terraform output -raw get_credentials)
kubectl get nodes -o wide        # INTERNAL-IP only, no EXTERNAL-IP: the nodes are private
kubectl get gatewayclass         # gke-l7-global-external-managed and others
```

### 4. Build and push the images (first time by hand; CI does it afterwards)

```bash
cd ../../../..   # repo root
REG=$(terraform -chdir=infra/terraform/envs/dev output -raw registry_url)
TAG=v0.1.0
gcloud auth configure-docker ${REGION}-docker.pkg.dev
for s in api web worker; do
  docker build --platform linux/amd64 --build-arg SERVICE=$s -t $REG/$s:$TAG services
  docker push $REG/$s:$TAG
done
```

Your own user can push. The deployer service account is what CI uses.

### 5. Install the Helm chart

```bash
terraform -chdir=infra/terraform/envs/dev output -raw helm_values > /tmp/values-gke.yaml
cat /tmp/values-gke.yaml

helm upgrade --install snip deploy/helm/snip -n snip --create-namespace \
  -f /tmp/values-gke.yaml --set image.tag=$TAG --wait --timeout 10m
helm test snip -n snip --logs
```

### 6. Wait for the load balancer and certificate

```bash
kubectl -n snip get gateway snip -w            # PROGRAMMED=True after about 3 to 5 minutes
HOST=$(terraform -chdir=infra/terraform/envs/dev output -raw hostname)
curl -I http://$HOST/                           # 301 to https
gcloud compute ssl-certificates describe snip-cert --global --format='value(managed.status)'
# PROVISIONING, then ACTIVE (15 to 60 minutes). Then:
curl -s https://$HOST/ | head
open https://$HOST
```

### 7. Check Workload Identity and observability

```bash
# The worker writes daily/<date>.json every 15 minutes (EXPORT_INTERVAL) using only its KSA identity
gcloud storage ls gs://$(terraform -chdir=infra/terraform/envs/dev output -raw export_bucket)/daily/
kubectl -n snip logs deploy/snip-worker | grep exported

# Load test, then watch the HPA (and the cluster autoscaler adding a node if needed)
scripts/load-test.sh 300 40
kubectl -n snip get hpa -w
```

- **Logs**: Logs Explorer with `resource.type="k8s_container" resource.labels.namespace_name="snip" jsonPayload.route="/r/{code}"`. The severity is parsed from the JSON.
- **Metrics**: Metrics Explorer, PromQL tab: `sum by (route) (rate(snip_http_requests_total{namespace="snip"}[1m]))` and `snip_worker_stream_lag`.

### 8. Turn on keyless CI/CD

In the GitHub repo, open **Settings → Environments** and create an environment named `production`. Optionally add yourself as a required reviewer. Then add these **repository variables** under **Settings → Secrets and variables → Actions → Variables**:

| Variable | Value |
|---|---|
| `GCP_PROJECT_ID` | your project ID |
| `GCP_REGION` | `us-central1` |
| `GKE_CLUSTER` | `terraform output -raw cluster_name` |
| `GKE_LOCATION` | `terraform output -raw cluster_location` |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | `terraform output -raw workload_identity_provider` |
| `GCP_DEPLOYER_SA` | `terraform output -raw deployer_service_account` |
| `HELM_VALUES_GKE` | the whole output of `terraform output -raw helm_values` |
| `APP_URL` | `https://<hostname>` |

No secrets are needed. Push a change under `services/` or run **Actions → deploy-gke → Run workflow**. The workflow exchanges GitHub's OIDC token for a one-hour Google token, pushes images tagged with the commit SHA, runs `helm upgrade --rollback-on-failure` over the cluster's IAM-authenticated DNS endpoint (so runner IPs never need allow-listing), then runs `helm test`.

### 9. Tear down

```bash
helm uninstall snip -n snip          # releases the load balancer first
cd infra/terraform/envs/dev && terraform destroy
gcloud storage rm -r gs://${PROJECT_ID}-tfstate   # optional: removes state history too
```

### Optional: Memorystore instead of in-cluster Redis

Set `enable_memorystore = true` and apply. It costs about $35 a month. Then:

```bash
cd infra/terraform/envs/dev
kubectl -n snip create secret generic redis-auth --from-literal=password="$(terraform output -raw redis_auth_string)"
helm upgrade snip ../../../../deploy/helm/snip -n snip -f /tmp/values-gke.yaml --set image.tag=$TAG \
  --set redis.mode=external --set redis.host="$(terraform output -raw redis_host)" --set redis.existingSecret=redis-auth
```

---

## Design decisions

- **GKE Standard, zonal, Spot.** Autopilot would hide node pools, node service accounts and Spot trade-offs, which are the things worth showing here. A zonal control plane is free under the GKE free tier. For production, use a regional cluster plus a second, on-demand node pool.
- **Gateway API, not Ingress.** It is the direction Kubernetes networking is going, it is role-oriented, and the same `HTTPRoute` works on GKE and locally (Envoy Gateway). The HTTP listener only redirects; TLS ends at Google's edge with a Google-managed certificate.
- **IAM on the KSA principal, not GSA impersonation.** Workload Identity Federation for GKE lets IAM name `principal://…/subject/ns/snip/sa/snip-worker` directly, so there is no extra Google service account and no annotation to keep in sync.
- **CI trusted per environment, not per repo.** The deployer can only be impersonated by tokens whose subject is `repo:<owner>/<repo>:environment:production`, so a workflow on a feature branch cannot deploy, even from the same repo.
- **Redis stream with a consumer group, not a counter on the hot path.** Redirect latency stays flat under load, the worker scales horizontally, and a crash mid-batch does not double-count because increments and `XACK` share one transaction.
- **Readiness is not liveness.** `/readyz` checks Redis and removes a pod from the load balancer; `/healthz` only says the process is alive, so a Redis outage does not cause a restart storm.
- **Worker PDB uses `maxUnavailable: 1`.** `minAvailable: 1` with a single replica would block every node drain and every GKE auto-upgrade.

## Cost

Rough on-demand prices for `us-central1`. Check the [GCP pricing calculator](https://cloud.google.com/products/calculator) for current figures.

| Item | Running 24/7 | For a 3-hour demo |
|---|---|---|
| GKE zonal control plane | $0 (free tier credit covers one zonal cluster) | $0 |
| 1 to 2 × e2-standard-2 **Spot** nodes | about $15 to $30 a month | about $0.05 |
| Global external ALB (forwarding rule) | about $18 a month | about $0.08 |
| Cloud NAT gateway plus data | about $1 to $3 a month | under $0.01 |
| Artifact Registry, GCS, Logging and Monitoring at demo volume | under $1 a month | about $0 |
| Memorystore Basic 1 GB (optional, off by default) | about $35 a month | about $0.15 |

Guard rails in code: Spot nodes, autoscaling capped at 3 nodes, image cleanup policies, a 90-day bucket lifecycle, GKE cost allocation labels, and an optional `google_billing_budget` alert at 50, 90 and 100%.

## Troubleshooting notes (things that went wrong while building this)

- **An HPA counted a debug pod.** A probe pod started with the `app.kubernetes.io/name=api` label matched the Deployment's selector, and the HPA reported `missing request for cpu in container probe-as-api`. Test pods must never reuse an app's selector labels; `scripts/load-test.sh` uses a dedicated `smoke-test` label that the NetworkPolicy allows.
- **kind on a cgroup v1 host.** Kubernetes 1.35 and later refuse cgroup v1 by default; `deploy/kind/kind-config.yaml` sets `failCgroupV1: false`. Some sandboxed hosts also forbid lowering `oom_score_adj`, which the containerd patch `restrict_oom_score_adj = true` handles. Both are harmless on normal machines.
- **GKE load balancer stays unhealthy.** The default health check hits `/`, which is fine for `web` but not for `api`. The chart ships `HealthCheckPolicy` objects pointing at `/readyz`, and Terraform opens `35.191.0.0/16` and `130.211.0.0/22`.
- **Certificate stuck in `PROVISIONING`.** The hostname must resolve to the Gateway's IP and port 80 or 443 must be serving. Check `kubectl -n snip describe gateway snip`.

## Roadmap

- Second environment (`envs/prod`) with a regional cluster and an on-demand node pool.
- Binary Authorization with attestations from the CI build.
- SLO burn-rate alerts on `snip_http_requests_total` (see my [sre-slo-platform](https://github.com/onkar-devworks/sre-slo-platform) repo).
- Progressive delivery with canary analysis (see [canary-guard](https://github.com/onkar-devworks/canary-guard)).

This is part 1 of a series: **GKE** (this repo), then EKS, AKS and a cloud-agnostic Kubernetes build.
