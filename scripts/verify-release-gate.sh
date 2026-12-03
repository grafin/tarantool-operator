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
helm template smoke ./charts/tarantool-cluster -n tarantool-demo \
  -f ./charts/tarantool-cluster/examples/ce.yaml >/dev/null
if ! helm template smoke ./charts/tarantool-cluster -n tarantool-demo \
  -f ./charts/tarantool-cluster/examples/ce.yaml | grep -q 'kind: TarantoolCluster'; then
  fail "ce example must render TarantoolCluster"
fi
if ! helm template smoke ./charts/tarantool-cluster -n tarantool-demo \
  -f ./charts/tarantool-cluster/examples/ce.yaml | grep -q 'file: {}'; then
  fail "ce example must render configStorage.file"
fi

make generate vet test glint archlint charts-lint verify-crd

echo "verify-release-gate: OK"
