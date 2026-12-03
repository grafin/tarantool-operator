#!/usr/bin/env bash
# Install standalone charts into the kube context from KUBECONFIG / KUBE_CONTEXT.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OP_NS="${OP_NS:-tarantool-system}"
APP_NS="${APP_NS:-tarantool-demo}"
OP_RELEASE="${OP_RELEASE:-tarantool-op}"
APP_RELEASE="${APP_RELEASE:-demo}"

KUBE_CTX=()
if [[ -n "${KUBE_CONTEXT:-}" ]]; then
  KUBE_CTX=(--kube-context "$KUBE_CONTEXT")
  echo "==> kube context: $KUBE_CONTEXT"
fi

echo "==> helm lint"
helm lint "$ROOT/charts/tarantool-operator"
helm lint "$ROOT/charts/tarantool-cluster"

echo "==> operator → $OP_NS (secrets Role in $APP_NS)"
helm "${KUBE_CTX[@]}" upgrade --install "$OP_RELEASE" "$ROOT/charts/tarantool-operator" \
  -n "$OP_NS" --create-namespace --wait --timeout 3m \
  --set "rbac.secretNamespaces[0]=${APP_NS}"

echo "==> cluster → $APP_NS"
helm "${KUBE_CTX[@]}" upgrade --install "$APP_RELEASE" "$ROOT/charts/tarantool-cluster" \
  -n "$APP_NS" --create-namespace "$@"

echo "==> status"
kubectl "${KUBE_CTX[@]}" -n "$OP_NS" get deploy,pods
kubectl "${KUBE_CTX[@]}" -n "$APP_NS" get tarantoolclusters,pods,sa,secret
echo "OK. Override: KUBE_CONTEXT=… OP_NS=… APP_NS=… $0 --set topology.replicas=2"
