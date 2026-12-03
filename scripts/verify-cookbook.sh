#!/usr/bin/env bash
# Static checks that COOKBOOK.md paths, examples, and rendered chart names match the repo.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
FAIL=0

ok() { printf 'OK  %s\n' "$*"; }
bad() { printf 'FAIL %s\n' "$*" >&2; FAIL=1; }

deployment_name() {
  local chart=$1 ns=$2
  helm template smoke "./charts/$chart" -n "$ns" 2>/dev/null \
    | awk '/^kind: Deployment$/{getline; getline; print $2; exit}'
}

printf '==> helm lint + template (make charts-lint)\n'
make charts-lint >/dev/null

printf '==> example overlays referenced in COOKBOOK\n'
for f in \
  charts/tarantool-cluster/examples/ce.yaml \
  charts/tarantool-cluster/examples/backup-box-only.yaml \
  charts/tarantool-cluster/examples/full-features.yaml \
  scripts/charts-kind-install.sh; do
  if [[ -f "$f" ]]; then ok "$f"; else bad "missing $f"; fi
done

printf '==> operator Deployment names (must match COOKBOOK diagnostics)\n'
tdb=$(deployment_name tarantool-operator tarantool-system)
[[ "$tdb" == "tarantool-operator-lifecycle" ]] && ok "tarantool-operator → $tdb" || bad "tarantool-operator: want tarantool-operator-lifecycle, got ${tdb:-<none>}"

printf '==> matrix image defaults (product.go)\n'
rg -q 'tarantool/tdb/tarantooldb/tarantooldb' test/matrix/harness/product.go && ok 'TDB APP repo'

printf '==> kubectl CR resource names (optional; needs CRDs in cluster)\n'
if kubectl api-resources -o name 2>/dev/null | rg -q 'tarantoolclusters.tarantooldb'; then
  for r in tarantoolclusters ttclusters; do
    kubectl api-resources -o name 2>/dev/null | rg -q "^${r}\." && ok "api-resources: $r" \
      || bad "missing api-resource $r"
  done
else
  printf 'SKIP no Tarantool CRDs in current kube context\n'
fi

if [[ "$FAIL" -ne 0 ]]; then
  echo "verify-cookbook: FAILED" >&2
  exit 1
fi
echo "verify-cookbook: all static checks passed"
echo "Full install smoke: KUBE_CONTEXT=… make e2e-matrix-one PKG=tdb RUN=Test_1x1"
