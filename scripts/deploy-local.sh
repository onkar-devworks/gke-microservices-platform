#!/usr/bin/env bash
# Builds the three images, side-loads them into kind and installs the chart.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TAG="${TAG:-local}"

for svc in api web worker; do
  docker build -q --build-arg SERVICE=$svc -t "snip-$svc:$TAG" "$ROOT/services"
  kind load docker-image --name snip "snip-$svc:$TAG"
done

helm upgrade --install snip "$ROOT/deploy/helm/snip" -n snip --create-namespace \
  -f "$ROOT/deploy/kind/values-kind.yaml" --set image.tag="$TAG" --wait --timeout 5m
helm test snip -n snip --logs

kubectl -n snip wait --for=condition=Programmed gateway/snip --timeout=180s
echo
echo "Open http://localhost:8080"
