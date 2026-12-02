#!/usr/bin/env bash
# Automated release gates (local pre-tag). Helm/charts checks are not run in CI.
# Usage: ./scripts/verify-release-gate.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

HELM_INSTALL_DIR="${CI_PROJECT_DIR:-$ROOT}/.ci/bin"
bash "$ROOT/scripts/ensure-helm.sh"
export PATH="$HELM_INSTALL_DIR:$PATH"

fail() {
  echo "verify-release-gate: FAIL — $*" >&2
  exit 1
}

echo "==> CE smoke (ce helm template)"
helm template smoke ./charts/tarantooldb -n tdb-demo \
  -f ./charts/tarantooldb/examples/ce.yaml >/dev/null
if ! helm template smoke ./charts/tarantooldb -n tdb-demo \
  -f ./charts/tarantooldb/examples/ce.yaml | grep -q 'kind: TdbCluster'; then
  fail "ce example must render TdbCluster"
fi
if ! helm template smoke ./charts/tarantooldb -n tdb-demo \
  -f ./charts/tarantooldb/examples/ce.yaml | grep -q 'file: {}'; then
  fail "ce example must render configStorage.file"
fi

make generate vet test glint archlint charts-lint verify-crd verify-platform-labels verify-product-imports

echo "verify-release-gate: OK"
