# ADR: Tarantool Operator SDK (multi-product)

Status: **accepted**  
Date: 2026-08-25

## Context

Four Helm charts share one platform (etcd centralized config, `tt cluster publish`, storage/router pods, TCM, backup):

| Chart | Product |
|-------|---------|
| `charts/tarantool-sample` | plain Tarantool sample |
| `charts/tarantooldb` | TarantoolDB (CRUD + dictionary) |
| `charts/tarantool-queue` | Queue Enterprise |
| `charts/tarantool-columnstore` | Column Store |

Today that platform lives inside this repo and `RenderConfigYAML` hardcodes TDB roles (`roles.crud-*`, `app.vshard_bootstrapper`). TQE/TCS cannot reuse it without forking.

Colleagues confirmed: **one TDB operator binary** covers both plain Tarantool and TarantoolDB — they differ mainly by **roles / app.module / prefix / image** in config (chart values), not by a second manager.

## Decision

1. Extract a **SDK library** (`pkg/sdk`, later `sdk/` module): platform only — workloads, config render/publish, network, recovery, full backup helpers.
2. **Product operators** own CRD Kind, webhooks, status, addons (spaces, gRPC, scheduler), charts, e2e cases.
3. Products call SDK via `cluster.Handle`: **core** `PlatformSpec` + **ConfigDesire** + **OpsDesire** + hooks/mutator/augmenter. Product-private data lives on `Handle.Product` (opaque to SDK).
4. **`PlatformSpec` is not a god-object** — only shared workload/network/recovery desire. Config.yml knobs → `ConfigDesire`; backup/restore → `OpsDesire`; product-only → `Handle.Product` / hooks.
5. **`tdb-operator` = Tarantool + TarantoolDB** via Spec/chart defaults (roles, module). No separate tarantool-operator.
6. TQE and TCS = separate Kind/manager packages when introduced.
7. Shared nested CRD types → `pkg/sdk/api/common/v1alpha1`; root Kind stays product-owned.
8. Backup/restore product model → **full-only** (chart semantics, CSI-safe Pod+PVC). Soft-deprecate hot-memtx / replica-cold / walContinuous.

### Placement rule

- Needed by ≥2 products → SDK (or `test/framework`).
- Product-only → `operators/<product>/`.
- SDK **must not** import product API (`operators/*/api` Kind).

### Layers

```text
L1 Product (cmd, Kind, sdkadapt, addons, charts)
L2 sdk/pipeline
L3 workload | config | network | recovery | ops
L4 jobs | topology | placement | tt | naming
L5 meta | k8sbuild | k8scheck
A0 sdk/api/common  A1 sdk/types
```

## Consequences

- Config roles become **hooks/Spec**, not hardcoded strings in SDK render.
- ExtRepl side groups / peer-in-shard stay TDB-specific (augmenter or product hook extra).
- Monorepo `operators/{tdb,tqe,tcs}` is the target layout; interim work uses `pkg/sdk` inside this module.
- Detailed checklist: [SDK_SPEC.md](SDK_SPEC.md).

## Non-goals

Vault, NetworkPolicy, Ingress, tenant RBAC, StatefulSet as source of truth, Bitnami etcd extras inside SDK.
