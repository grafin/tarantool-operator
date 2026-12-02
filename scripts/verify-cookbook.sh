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
  charts/tarantooldb/examples/ce.yaml \
  charts/tarantooldb/examples/backup-box-only.yaml \
  charts/tarantooldb/examples/full-features.yaml \
  charts/tarantool-queue/examples/grpc.yaml \
  charts/tarantool-columnstore/examples/scheduler.yaml \
  scripts/charts-kind-install.sh; do
  if [[ -f "$f" ]]; then ok "$f"; else bad "missing $f"; fi
done

printf '==> operator Deployment names (must match COOKBOOK diagnostics)\n'
tdb=$(deployment_name tdb-operator tdb-system)
[[ "$tdb" == "tdb-operator-lifecycle" ]] && ok "tdb-operator → $tdb" || bad "tdb-operator: want tdb-operator-lifecycle, got ${tdb:-<none>}"

tqe=$(deployment_name tqe-operator tqe-system)
[[ "$tqe" == "tqe-operator" ]] && ok "tqe-operator → $tqe" || bad "tqe-operator: want tqe-operator, got ${tqe:-<none>}"

tcs=$(deployment_name tcs-operator tcs-system)
[[ "$tcs" == "tcs-operator" ]] && ok "tcs-operator → $tcs" || bad "tcs-operator: want tcs-operator, got ${tcs:-<none>}"

printf '==> matrix image defaults (product.go)\n'
rg -q 'tarantool/tdb/tarantooldb/tarantooldb' test/matrix/harness/product.go && ok 'TDB APP repo'
rg -q 'message-queue-ee' test/matrix/harness/product.go && ok 'TQE APP repo'
rg -q 'tarantool_column_store' test/matrix/harness/product.go && ok 'TCS APP repo'

printf '==> kubectl CR resource names (optional; needs CRDs in cluster)\n'
if kubectl api-resources -o name 2>/dev/null | rg -q 'tdbclusters.tarantooldb'; then
  for r in tdbclusters tqeclusters tcsclusters ttclusters; do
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
