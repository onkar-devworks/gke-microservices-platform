.PHONY: help test lint kind-up deploy-local load-test kind-down tf-check

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

test: ## Go unit tests with the race detector
	cd services && go vet ./... && go test -race -cover ./...

lint: ## Helm lint + render + schema validation
	helm lint deploy/helm/snip -f deploy/kind/values-kind.yaml
	helm template snip deploy/helm/snip \
	  --api-versions networking.gke.io/v1/HealthCheckPolicy \
	  --api-versions monitoring.googleapis.com/v1/PodMonitoring \
	  --set image.registry=example --set gateway.hostname=snip.example.com --set gateway.tls.preSharedCert=cert \
	| kubeconform -strict -summary -schema-location default \
	  -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'

tf-check: ## terraform fmt, validate, tflint and offline tests
	cd infra/terraform && terraform fmt -recursive -check
	cd infra/terraform/envs/dev && terraform init -backend=false -input=false >/dev/null && terraform validate && terraform test
	cd infra/terraform/modules/gke && terraform init -backend=false -input=false >/dev/null && terraform test
	cd infra/terraform/modules/github-oidc && terraform init -backend=false -input=false >/dev/null && terraform test
	cd infra/terraform && tflint --init && tflint --recursive --config "$$PWD/.tflint.hcl"

kind-up: ## Local 3-node cluster with Calico, metrics-server, Envoy Gateway
	scripts/kind-up.sh

deploy-local: ## Build images, load into kind, helm install + helm test
	scripts/deploy-local.sh

load-test: ## Drive traffic to trigger the HPA
	scripts/load-test.sh

kind-down: ## Delete the local cluster
	kind delete cluster --name snip
