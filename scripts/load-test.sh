#!/usr/bin/env bash
# Generates redirect traffic from inside the cluster to make the HPA scale.
# The pod creates its own short link, then hammers /r/<code> in parallel.
# Usage: scripts/load-test.sh [seconds] [parallel]
set -euo pipefail
DURATION="${1:-180}"
PARALLEL="${2:-20}"
NS=snip

kubectl -n $NS delete pod loadgen --ignore-not-found >/dev/null
# The smoke-test label is what the chart's NetworkPolicy allows to call the API.
# Never give test pods an app label (name=api): the HPA would count them.
kubectl -n $NS run loadgen --restart=Never --image=curlimages/curl:8.17.0 \
  --labels=app.kubernetes.io/instance=snip,app.kubernetes.io/name=smoke-test -- sh -c "
    code=\$(curl -fsS -H 'Content-Type: application/json' -d '{\"url\":\"https://kubernetes.io\"}' http://snip-api:8080/api/links | sed -n 's/.*\"code\":\"\\([^\"]*\\)\".*/\\1/p')
    [ -n \"\$code\" ] || { echo 'could not create link'; exit 1; }
    echo \"load target /r/\$code for ${DURATION}s with ${PARALLEL} workers\"
    end=\$((\$(date +%s)+$DURATION))
    for i in \$(seq $PARALLEL); do (while [ \$(date +%s) -lt \$end ]; do curl -s -o /dev/null http://snip-api:8080/r/\$code; done) & done
    wait; echo done"
kubectl -n $NS wait --for=condition=Ready pod/loadgen --timeout=60s >/dev/null || true
sleep 3
kubectl -n $NS logs loadgen | head -1
echo "watch it: kubectl -n $NS get hpa -w"
