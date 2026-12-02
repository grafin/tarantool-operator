#!/usr/bin/env bash
# verify-crd.sh — keep generated CRDs committed; optionally compare to external copy.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

MULTI_CRDS=(
  config/crd/bases/tarantool.example.org_ttclusters.yaml
  config/crd/bases/tarantool.example.org_ttreplicasets.yaml
  config/crd/bases/tarantool.example.org_tdbclusters.yaml
  config/crd/bases/tarantool.example.org_tdbstorages.yaml
  config/crd/bases/tarantool.example.org_tdbrouters.yaml
  config/crd/bases/tarantool.example.org_tdbbackups.yaml
  config/crd/bases/tarantool.example.org_tdbrestores.yaml
  config/crd/bases/queue.dataplatform.vk.team_tqeclusters.yaml
  config/crd/bases/queue.dataplatform.vk.team_tqestorages.yaml
  config/crd/bases/queue.dataplatform.vk.team_tqerouters.yaml
  config/crd/bases/queue.dataplatform.vk.team_tqebackups.yaml
  config/crd/bases/queue.dataplatform.vk.team_tqerestores.yaml
  config/crd/bases/columnstore.dataplatform.vk.team_tcsclusters.yaml
  config/crd/bases/columnstore.dataplatform.vk.team_tcsaggregators.yaml
  config/crd/bases/columnstore.dataplatform.vk.team_tcsbackups.yaml
  config/crd/bases/columnstore.dataplatform.vk.team_tcsrestores.yaml
)
EXT_DEFAULT="${EXTERNAL_CRD:-${STARS_CRD:-}}"

echo "==> regenerate CRD"
make generate >/dev/null

for crd in "${MULTI_CRDS[@]}"; do
  if [[ ! -f "$crd" ]]; then
    echo "ERROR: missing generated CRD $crd (run make generate)" >&2
    exit 1
  fi
  if ! git diff --quiet -- "$crd"; then
    echo "ERROR: $crd is out of date; commit make generate output" >&2
    git --no-pager diff -- "$crd" | head -n 40 >&2
    exit 1
  fi
done
echo "OK: product + platform CRDs committed"

if [[ -z "${EXT_DEFAULT}" || ! -f "${EXT_DEFAULT}" ]]; then
  echo "WARN: external CRD not found (set EXTERNAL_CRD=...); skipping identity check"
  exit 0
fi

echo "==> compare identity with external CRD: $EXT_DEFAULT"
python3 - "$EXT_DEFAULT" <<'PY'
import sys, yaml

ext_path = sys.argv[1]
with open(ext_path) as f:
    ext = yaml.safe_load(f)

def identity(doc):
    spec = doc["spec"]
    names = spec["names"]
    return {
        "group": spec["group"],
        "kind": names["kind"],
        "plural": names["plural"],
        "singular": names["singular"],
        "shortNames": sorted(names.get("shortNames") or []),
        "scope": spec["scope"],
    }

print("external CRD identity:", identity(ext))
PY
