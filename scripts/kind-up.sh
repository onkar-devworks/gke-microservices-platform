#!/usr/bin/env bash
# Creates the local kind cluster with the same building blocks the GKE setup
# relies on: a NetworkPolicy-enforcing CNI (Calico), metrics-server (for HPA)
# and a Gateway API controller (Envoy Gateway).
set -euo pipefail

CLUSTER=snip
CALICO_VERSION=v3.31.0
METRICS_SERVER_VERSION=v0.8.0
ENVOY_GATEWAY_VERSION=v1.6.0
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if ! kind get clusters | grep -qx "$CLUSTER"; then
  kind create cluster --config "$ROOT/deploy/kind/kind-config.yaml"
fi

echo "==> Calico ${CALICO_VERSION}"
kubectl apply --server-side -f "https://raw.githubusercontent.com/projectcalico/calico/${CALICO_VERSION}/manifests/calico.yaml" >/dev/null
kubectl -n kube-system rollout status ds/calico-node --timeout=300s
kubectl wait --for=condition=Ready nodes --all --timeout=300s

echo "==> metrics-server ${METRICS_SERVER_VERSION}"
curl -fsSL "https://github.com/kubernetes-sigs/metrics-server/releases/download/${METRICS_SERVER_VERSION}/components.yaml" \
  | sed 's/- --metric-resolution=15s/- --metric-resolution=15s\n        - --kubelet-insecure-tls/' \
  | kubectl apply -f - >/dev/null
kubectl -n kube-system rollout status deploy/metrics-server --timeout=300s

echo "==> Envoy Gateway ${ENVOY_GATEWAY_VERSION}"
helm upgrade --install eg oci://docker.io/envoyproxy/gateway-helm --version "$ENVOY_GATEWAY_VERSION" \
  -n envoy-gateway-system --create-namespace --wait --timeout 5m >/dev/null
kubectl apply -f "$ROOT/deploy/kind/envoy-gateway.yaml"

echo "Cluster ready. Next: make deploy-local"
