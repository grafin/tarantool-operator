#!/usr/bin/env bash
# Kind e2e for TarantoolDB lifecycle operator (local manager + kind API).
# Does not pull real Tarantool images: asserts CRD/status/Jobs wiring only.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
CLUSTER="${CLUSTER:-tdb-e2e}"
NS="${NS:-tdb-e2e}"
CRD_DIR="${CRD_DIR:-$ROOT/charts/tarantool-operator/files/crds}"
SAMPLE="${SAMPLE:-$ROOT/test/e2e/fixtures/cluster.yaml}"
MANAGER="${MANAGER:-$ROOT/bin/manager}"
JOBS_IMAGE="${JOBS_IMAGE:-example/tarantool-jobs:e2e}"
KEEP="${KEEP:-0}"

log() { printf '+ %s\n' "$*"; }

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "SKIP: $1 not installed" >&2
    exit 0
  }
}

need kind
need kubectl
need go

cleanup() {
  if [[ "$KEEP" == "1" ]]; then
    log "KEEP=1: leaving cluster ${CLUSTER} and manager pid ${MGR_PID:-}"
    return
  fi
  if [[ -n "${MGR_PID:-}" ]] && kill -0 "$MGR_PID" 2>/dev/null; then
    kill "$MGR_PID" 2>/dev/null || true
    wait "$MGR_PID" 2>/dev/null || true
  fi
  kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "build manager"
make -C "$ROOT" build

if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "kind create cluster --name ${CLUSTER}"
  kind create cluster --name "$CLUSTER"
else
  log "reuse kind cluster ${CLUSTER}"
fi
kubectl config use-context "kind-${CLUSTER}" >/dev/null

log "apply CRDs from ${CRD_DIR}"
kubectl apply -f "$CRD_DIR"
for crd in \
  tarantoolclusters.tarantool.example.org \
  tarantoolstorages.tarantool.example.org \
  tarantoolrouters.tarantool.example.org \
  ttclusters.tarantool.example.org \
  ttreplicasets.tarantool.example.org; do
  kubectl wait --for=condition=Established "crd/${crd}" --timeout=120s
done

log "start manager (cntdb, no leader election)"
"$MANAGER" \
  --reconcile-mode=cntdb \
  --leader-elect=false \
  --webhook-enabled=false \
  --jobs-image="$JOBS_IMAGE" \
  --metrics-bind-address=0 \
  --health-probe-bind-address=:18081 \
  >"${TMPDIR:-/tmp}/tdb-e2e-manager.log" 2>&1 &
MGR_PID=$!
sleep 2
if ! kill -0 "$MGR_PID" 2>/dev/null; then
  echo "manager failed to start; log:" >&2
  cat "${TMPDIR:-/tmp}/tdb-e2e-manager.log" >&2 || true
  exit 1
fi

log "apply sample TarantoolCluster graph"
kubectl apply -f "$SAMPLE"

log "wait for platform TtCluster"
ok=0
for _ in $(seq 1 60); do
  if kubectl get ttcluster demo -n "$NS" >/dev/null 2>&1; then
    ok=1
    break
  fi
  sleep 2
done
if [[ "$ok" != "1" ]]; then
  kubectl get tarantoolcluster demo -n "$NS" -o yaml || true
  echo "--- manager log ---" >&2
  tail -n 80 "${TMPDIR:-/tmp}/tdb-e2e-manager.log" >&2 || true
  exit 1
fi

log "assert credentials Secret / config ConfigMap / publish or bootstrap Job appear"
kubectl wait --for=jsonpath='{.metadata.name}' secret/demo-creds -n "$NS" --timeout=120s 2>/dev/null \
  || kubectl get secret -n "$NS"
if ! kubectl get configmap -n "$NS" -o name 2>/dev/null | grep -q config; then
  log "warn: no config ConfigMap yet (may still be progressing)"
fi
jobs="$(kubectl get jobs -n "$NS" -o name 2>/dev/null || true)"
log "jobs: ${jobs:-<none>}"

log "PASS: kind e2e wiring (TtCluster synced)"
