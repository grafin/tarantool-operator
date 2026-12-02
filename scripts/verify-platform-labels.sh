#!/usr/bin/env bash
# Gate: platform labels/annotations use tarantool.example.org only.
# Product API groups (queue/columnstore/tarantooldb CRD groups) are allowed outside pkg/sdk.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

fail=0

echo "verify-platform-labels: pkg/sdk must not reference product label domains"
while IFS= read -r f; do
  if grep -qE 'queue\.dataplatform|columnstore\.dataplatform' "$f"; then
    echo "ERROR: product domain in SDK source: $f" >&2
    fail=1
  fi
done < <(find pkg/sdk -name '*.go')

echo "verify-platform-labels: cluster charts must not stamp product-domain ops annotations"
for chart in charts/tarantool-queue charts/tarantool-columnstore charts/tarantooldb charts/tarantool-sample; do
  if [[ -d "$chart/templates" ]] && grep -rqE '(queue|columnstore)\.dataplatform\.vk\.team/(jobs-serviceaccount|job|role|shard|replica|vshard-role)' "$chart/templates" 2>/dev/null; then
    echo "ERROR: product-domain platform annotation in $chart/templates" >&2
    fail=1
  fi
done

if [[ "$fail" -ne 0 ]]; then
  exit 1
fi

echo "verify-platform-labels: OK"
