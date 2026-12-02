#!/usr/bin/env bash
# Ensure product operators do not import each other's packages.
# Complements go-arch-lint (repo layers) with explicit cross-product check.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

products=(tdb tqe tcs)
failed=0

for src in "${products[@]}"; do
  for dst in "${products[@]}"; do
    if [[ "$src" == "$dst" ]]; then
      continue
    fi
    pattern="tarantool-operator/operators/${dst}/"
    while IFS= read -r -d '' file; do
      if grep -q "$pattern" "$file"; then
        echo "verify-product-imports: operators/$src must not import operators/$dst" >&2
        echo "  $file" >&2
        failed=1
      fi
    done < <(find "operators/$src" -name '*.go' ! -name '*_test.go' -print0 2>/dev/null)
  done
done

if [[ "$failed" -ne 0 ]]; then
  exit 1
fi

echo "verify-product-imports: OK"
