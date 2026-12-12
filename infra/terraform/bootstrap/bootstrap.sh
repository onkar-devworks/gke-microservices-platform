#!/usr/bin/env bash
# One-time setup before the first `terraform init`: enables the APIs Terraform
# itself needs and creates a versioned GCS bucket for remote state.
# Usage: ./bootstrap.sh <PROJECT_ID> [REGION]
set -euo pipefail

PROJECT_ID="${1:?usage: $0 <PROJECT_ID> [REGION]}"
REGION="${2:-us-central1}"
BUCKET="${PROJECT_ID}-tfstate"

gcloud config set project "$PROJECT_ID"
gcloud services enable cloudresourcemanager.googleapis.com serviceusage.googleapis.com storage.googleapis.com

if ! gcloud storage buckets describe "gs://${BUCKET}" >/dev/null 2>&1; then
  gcloud storage buckets create "gs://${BUCKET}" \
    --location="$REGION" \
    --uniform-bucket-level-access \
    --public-access-prevention
fi
# Versioning lets you recover a corrupted or deleted state file.
gcloud storage buckets update "gs://${BUCKET}" --versioning

echo
echo "State bucket ready: gs://${BUCKET}"
echo "Next: cd ../envs/dev && terraform init -backend-config=\"bucket=${BUCKET}\""
