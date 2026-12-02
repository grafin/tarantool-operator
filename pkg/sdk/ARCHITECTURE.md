# Tarantool Operator SDK — Architecture

> **Source Code Navigation:** [`TtCluster`](../../operators/tt/api/v2alpha1/ttcluster_types.go) is the platform CR that
> [`pipeline.Reconciler`](pipeline/pipeline.go) reconciles after product controllers aggregate a multi-CR graph into
> [`cluster.Handle`](cluster/handle.go). For a full mapping of features to packages, see
> [Source Code Reference](#source-code-reference) below.
>
> Repo-wide contract: [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md). SDK decisions: [`docs/ADR_OPERATOR_SDK.md`](../../docs/ADR_OPERATOR_SDK.md).

This document describes the **platform SDK** (`pkg/sdk`): how multi-product operators (TDB / TQE / TCS) share one
control loop without importing each other's Kind. Product-specific CRDs, webhooks, and addons live under
`operators/{tdb,tqe,tcs}`.

## Design Philosophy

- **No StatefulSet as source of truth** — individual Pods + PVCs with stable labels (`instance`, `role`, `shard`, `replica`).
- **Platform SDK is Kind-free** — products map CR → `cluster.Handle`; SDK never type-asserts `Handle.Product`.
- **One pipeline** — restore → workloads → config → post → addons; products plug in via hooks / augmenter / addons.
- **Instance Manager in operand pods** — `cmd/instance-manager` (PID 1) supervises Tarantool; operator does not invent HA Jobs.
- **Full-only backup** — scheduled backup via `OpsDesire.Backup`; legacy hot-memtx modes removed from reconcile.

## Where to look (decision tree)

Use this before browsing all of `pkg/sdk/`:

| You need to… | Start here |
| --- | --- |
| Change Pod / PVC / Service / labels | [`workload/`](workload/README.md) |
| Change config.yml / publish / bootstrap / restart | [`config/`](config/README.md) |
| Change reconcile **order** or status phases | [`pipeline/`](pipeline/README.md) |
| Map product CR → runtime state | `operators/{tdb,tqe,tcs}/adapt` + [`adapt/`](adapt/multicr_common.go) |
| Sync TtCluster ↔ group CRs | [`operators/tt/multicr/`](../../operators/tt/multicr/) |
| Product-only behavior (spaces, gRPC, scheduler) | `operators/*/addons`, `hooks`, `Handle.Product` |
| Shared CRD field shapes | [`api/common/v1alpha1/`](api/common/v1alpha1/types.go) |
| Extension interfaces | [`types/types.go`](types/types.go) (`ProductHooks`, `PodMutator`, `ConfigAugmenter`, `Addons`) |

**Rule:** if the change mentions a product Kind name, it belongs in `operators/*`, not SDK.

## Architectural Actors

```mermaid
graph TD
    subgraph Product["Product layer (operators/tdb|tqe|tcs)"]
        PC[Product CRs<br/>TdbCluster / TqeCluster / TcsCluster]
        PG[Group CRs<br/>Storage / Routers / Aggregator]
        ADAPT[adapt.AggregateMultiCR]
    end

    subgraph Platform["Platform layer (operators/tt)"]
        TTC[TtCluster]
        TTR[TtReplicaset]
    end

    subgraph SDK["pkg/sdk"]
        H[cluster.Handle]
        PL[pipeline.Reconciler]
        WL[workload.Reconciler]
        CFG[config.Reconciler]
        LC[lifecycle / instance / backup]
    end

    subgraph DataPlane["Data plane"]
        IM[Instance Manager<br/>cmd/instance-manager]
        TT[Tarantool / TCM / etcd]
    end

    PC --> ADAPT
    PG --> ADAPT
    TTC --> ADAPT
    TTR --> ADAPT
    ADAPT --> H
    H --> PL
    PL --> WL
    PL --> CFG
    PL --> LC
    WL -->|Pod PVC Service Job| K8s[(Kubernetes API)]
    IM -->|probes :8083| K8s
    TT --- IM
```

## Reconcile Pipeline

All products call the same orchestrator. Product controllers own validation, finalizers, watches, and status patching
around this loop.

```text
operators/*/adapt.AggregateMultiCR  →  cluster.Handle
  → pipeline.Reconciler.Reconcile
      1. ops.ReconcileRestoreEarly        (scaffold → member Jobs; blocks while running)
      2. workload.ReconcileAll            (+ recovery gates: PVC replace, pod bounce)
      3. config publish → restore-creds → bootstrap
      4. post: restart → upgrade → rebalance → discover → backup
      5. product addons                   (TDB spaces+extrepl; TQE gRPC; TCS scheduler)
```

Inside step 2 (`workload.ReconcileAll`): credentials → etcd → ConfigMap/Secret → storage → router → tcm → PDBs.

## Handle Model

Products project CR graphs into a single runtime object. SDK code operates on `*cluster.Handle` only.

| Field | Type | Responsibility |
| --- | --- | --- |
| `Object` | `client.Object` | Owner reference (usually `TtCluster`) |
| `Plat` | `types.PlatformSpec` | Topology, images, TLS, credentials, recovery |
| `Config` | `types.ConfigDesire` | config.yml hierarchy, publish target, failover |
| `Ops` | `types.OpsDesire` | Backup / restore knobs (zero = off) |
| `Hooks` | `types.ProductHooks` | Roles, bootstrap, fingerprint extras |
| `Mutator` | `types.PodMutator` | Pod template patches |
| `Augmenter` | `types.ConfigAugmenter` | Config document overlays (e.g. ExtRepl) |
| `Product` | `any` | Opaque product state; SDK never type-asserts |

Defined in [`cluster/handle.go`](cluster/handle.go) and [`types/types.go`](types/types.go).

## Source Code Reference

The tables below map **architectural components** to their implementation. **Core** entries form the backbone;
peripheral rows cover backup, lifecycle, delivery modes, and product extensions.

### Platform SDK (`pkg/sdk`)

| Category | Component | Contract / Types | Logic / Functions |
| --- | --- | --- | --- |
| **Core** | Runtime handle | [`cluster.Handle`](cluster/handle.go), [`types.PlatformSpec`](types/types.go), [`types.ConfigDesire`](types/types.go), [`types.OpsDesire`](types/types.go) | [`cluster/handle.go`](cluster/handle.go) |
| **Core** | Pipeline orchestrator | [`pipeline.Reconciler`](pipeline/pipeline.go), [`types.PipelineOptions`](types/types.go) | [`pipeline/pipeline.go`](pipeline/pipeline.go), [`pipeline/pipeline_steps.go`](pipeline/pipeline_steps.go), [`pipeline/post.go`](pipeline/post.go) |
| **Core** | Shared CRD shapes | [`api/common/v1alpha1`](api/common/v1alpha1/types.go) (`ImageSpec`, `NativeConfig`, `ConfigStorageSpec`, …) | [`api/common/v1alpha1/helpers.go`](api/common/v1alpha1/helpers.go) |
| **Core** | CR → Handle bridge | [`adapt`](adapt/multicr_common.go) (kind-free helpers) | [`adapt/hierarchy.go`](adapt/hierarchy.go), [`adapt/platform.go`](adapt/platform.go), [`adapt/graph.go`](adapt/graph.go) |
| **Multi-CR** | Hierarchy merge | `ConfigDesire.Hierarchy` | [`adapt/hierarchy.go`](adapt/hierarchy.go), [`config/hierarchy_merge.go`](config/hierarchy_merge.go) |
| **Workloads** | Pod / PVC / Service materialization | [`workload.Reconciler`](workload/reconcile.go) | [`workload/reconcile.go`](workload/reconcile.go) `ReconcileAll`, [`workload/cluster_ensurer.go`](workload/cluster_ensurer.go) |
| **Workloads** | Storage shards | [`workload/storage.go`](workload/storage.go) | [`workload/replicaset_ensurer.go`](workload/replicaset_ensurer.go), [`workload/spec.go`](workload/spec.go) |
| **Workloads** | Routers | — | [`workload/router.go`](workload/router.go) |
| **Workloads** | TCM | — | [`workload/tcm.go`](workload/tcm.go) |
| **Workloads** | etcd cluster | — | [`workload/etcd.go`](workload/etcd.go) |
| **Workloads** | Credentials Secret | — | [`workload/credentials.go`](workload/credentials.go) |
| **Workloads** | PDBs | — | [`workload/pdb.go`](workload/pdb.go) |
| **Workloads** | Workload labels / fingerprint | [`workload/meta`](workload/meta/meta.go) | [`workload/workloads_fp.go`](workload/workloads_fp.go), [`workload/observe.go`](workload/observe.go) |
| **Workloads** | Instance Manager sidecar | — | [`workload/instance_manager.go`](workload/instance_manager.go) |
| **Config** | Render config.yml / tcm.yml | [`config.Reconciler`](config/reconciler.go) | [`config/render.go`](config/render.go) `RenderConfigYAML`, [`config/goconf.go`](config/goconf.go) |
| **Config** | Publish to storage | `types.PublishTarget` | [`config/publish.go`](config/publish.go) `ReconcileConfigPublish`, [`config/publish_storage.go`](config/publish_storage.go) |
| **Config** | Bootstrap (vshard) | — | [`config/bootstrap.go`](config/bootstrap.go) `ReconcileBootstrap` |
| **Config** | Restart after publish | — | [`config/restart.go`](config/restart.go), [`config/restart/reload.go`](config/restart/reload.go) |
| **Config** | Fingerprints / drift | — | [`config/fingerprint.go`](config/fingerprint.go), [`config/drift.go`](config/drift.go) |
| **Config** | Validation (runtime) | — | [`config/validate.go`](config/validate.go), [`config/schema.go`](config/schema.go) |
| **Config delivery** | CE file / EE centralized | [`config/delivery/api.go`](config/delivery/api.go) | [`config/delivery/file/`](config/delivery/file/), [`config/delivery/centralized/`](config/delivery/centralized/) |
| **Network** | Managed Services | — | [`network/services.go`](network/services.go), [`network/reconciler.go`](network/reconciler.go) |
| **Network** | Prometheus CRDs | — | [`network/servicemonitor.go`](network/servicemonitor.go), [`network/prometheusrule.go`](network/prometheusrule.go) |
| **Recovery** | PVC replace / pod bounce | — | [`recovery/recovery.go`](recovery/recovery.go), [`recovery/reconciler.go`](recovery/reconciler.go) |
| **Restore** | Restore-early phase | [`ops.RestoreEarlyResult`](ops/restore_early.go) | [`ops/restore_early.go`](ops/restore_early.go), [`backup/restore_scaffold.go`](backup/restore_scaffold.go) |
| **Backup** | Scheduled full backup | `OpsDesire.Backup` | [`backup/backup.go`](backup/backup.go) |
| **Backup** | Restore member Jobs | — | [`backup/restore.go`](backup/restore.go), [`backup/members.go`](backup/members.go), [`backup/restore_creds.go`](backup/restore_creds.go) |
| **Lifecycle** | Rolling upgrade | [`lifecycle.UpgradeResult`](lifecycle/upgrade.go) | [`lifecycle/upgrade.go`](lifecycle/upgrade.go) |
| **Lifecycle** | Switchover | — | [`lifecycle/switchover.go`](lifecycle/switchover.go) |
| **Lifecycle** | Rebalance | — | [`lifecycle/rebalance.go`](lifecycle/rebalance.go) |
| **Lifecycle** | Schema upgrade | — | [`lifecycle/schema_upgrade.go`](lifecycle/schema_upgrade.go) |
| **Discover** | Instance topology | [`instance.Snapshot`](instance/discover.go) | [`instance/discover.go`](instance/discover.go), [`instance/discover_job.go`](instance/discover_job.go), [`instance/observed_role.go`](instance/observed_role.go) |
| **Jobs** | Shared Job builder | [`jobs.Job`](jobs/job.go) | [`jobs/job.go`](jobs/job.go), [`jobs/observe.go`](jobs/observe.go) |
| **Jobs** | tt CLI scripts | — | [`tt/scripts.go`](tt/scripts.go), [`tt/scripts/`](tt/scripts/) |
| **Edition** | CE / EE capabilities | [`edition.Capabilities`](edition/api.go) | [`edition/register.go`](edition/register.go), [`edition/admission.go`](edition/admission.go) |
| **Iproto** | Tarantool binary protocol | — | [`iproto/client.go`](iproto/client.go), [`iproto/cluster.go`](iproto/cluster.go), [`iproto/tls.go`](iproto/tls.go) |
| **Infra** | Naming / labels | [`platform.Scheme`](platform/scheme.go), [`naming`](naming/naming.go) | [`naming/naming.go`](naming/naming.go), [`naming/multicr.go`](naming/multicr.go) |
| **Infra** | K8s object builders | — | [`k8sbuild/builders.go`](k8sbuild/builders.go) |
| **Infra** | Reconcile error typing | — | [`k8scheck/check.go`](k8scheck/check.go) |
| **Infra** | Placement / scheduling | — | [`placement/scheduling.go`](placement/scheduling.go) |
| **Infra** | Topology helpers | [`topology.Desired`](topology/desired.go) | [`topology/desired.go`](topology/desired.go) |
| **Infra** | Status conditions | — | [`status/conditions.go`](status/conditions.go) |
| **Infra** | Operator metrics | — | [`metrics/metrics.go`](metrics/metrics.go) |
| **Infra** | etcd config watch | — | [`discovery/discovery.go`](discovery/discovery.go), [`discovery/watch_manager.go`](discovery/watch_manager.go) |
| **Runtime observe** | Static workload observer | — | [`runtime/observe/`](runtime/observe/) |

### Product operators (`operators/*`)

Product code owns Kind, admission, adapt, hooks, and addons. It **must not** import another product's API.

| Category | Product | Product CRDs (types) | Controller / adapt | Addons |
| --- | --- | --- | --- | --- |
| **Core** | TDB | [`TdbCluster`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go), [`TdbStorage`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go), [`TdbRouters`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go) | [`adapt/multi_cr.go`](../../operators/tdb/adapt/multi_cr.go), [`controller/tdbcluster_controller.go`](../../operators/tdb/controller/tdbcluster_controller.go) | [`addons/`](../../operators/tdb/addons/), [`spaces/`](../../operators/tdb/spaces/), [`extrepl/`](../../operators/tdb/extrepl/) |
| **Core** | TQE | [`TqeCluster`](../../operators/tqe/api/v1alpha1/tqe_multi_cr_types.go), [`TqeStorage`](../../operators/tqe/api/v1alpha1/tqe_multi_cr_types.go), [`TqeRouters`](../../operators/tqe/api/v1alpha1/tqe_multi_cr_types.go) | [`adapt/multi_cr.go`](../../operators/tqe/adapt/multi_cr.go), [`controller/tqecluster_controller.go`](../../operators/tqe/controller/tqecluster_controller.go) | [`addons/grpc.go`](../../operators/tqe/addons/grpc.go) |
| **Core** | TCS | [`TcsCluster`](../../operators/tcs/api/v1alpha1/tcs_multi_cr_types.go), [`TcsAggregator`](../../operators/tcs/api/v1alpha1/tcs_multi_cr_types.go) | [`adapt/multi_cr.go`](../../operators/tcs/adapt/multi_cr.go), [`controller/tcscluster_controller.go`](../../operators/tcs/controller/tcscluster_controller.go) | [`addons/scheduler.go`](../../operators/tcs/addons/scheduler.go) |
| **Platform** | TT | [`TtCluster`](../../operators/tt/api/v2alpha1/ttcluster_types.go), [`TtReplicaset`](../../operators/tt/api/v2alpha1/ttreplicaset_types.go) | [`controller/ttcluster_controller.go`](../../operators/tt/controller/ttcluster_controller.go), [`multicr/`](../../operators/tt/multicr/) | — |
| **Backup** | TDB | [`TdbCluster.spec.backup`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go), [`TdbBackup`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go), [`TdbRestore`](../../operators/tdb/api/v1alpha1/tdb_multi_cr_types.go) | [`controller/tdbbackup_controller.go`](../../operators/tdb/controller/tdbbackup_controller.go), [`tdbrestore_controller.go`](../../operators/tdb/controller/tdbrestore_controller.go), pipeline post-step | SDK: [`backup/`](backup/) |

### Operand binary

| Category | Component | Types | Logic |
| --- | --- | --- | --- |
| **Core** | Instance Manager | N/A | [`cmd/instance-manager/`](../../cmd/instance-manager/) — PID 1 in storage/router pods; kubelet probes on `:8083` |

## Extension Points

Use these instead of adding product `if` branches inside SDK packages.

| Hook | Interface | Product implements in |
| --- | --- | --- |
| Config roles / defaults | `types.ProductHooks` | `operators/*/hooks/` |
| Config overlay | `types.ConfigAugmenter` | e.g. [`operators/tdb/hooks/extrepl_aug.go`](../../operators/tdb/hooks/extrepl_aug.go) |
| Pod patches | `types.PodMutator` | `pkg/sdk/adapt/mutator.go` (`AppCommandMutator`) or product-specific in `operators/*/adapt/` |
| Pipeline step 5 | `types.Addons` | `operators/*/addons/` |
| Private product state | `Handle.Product` | e.g. [`operators/tdb/product/`](../../operators/tdb/product/) |

## Large Packages — Internal Map

When navigating fat packages, use **subdomain** not file count.

### `config/` (~55 files)

See [`config/README.md`](config/README.md) for the subdomain map.

**Known coupling:** `config` imports [`workload/meta`](workload/meta/meta.go) for labels — documented shared contract, not a layering violation to fix via archlint.

### `workload/` (~36 files)

See [`workload/README.md`](workload/README.md) for the subdomain map.

| Subdomain | Path | Entry points |
| --- | --- | --- |
| Orchestration | [`workload/reconcile.go`](workload/reconcile.go) | `ReconcileAll` |
| Per-role ensurers | [`workload/storage.go`](workload/storage.go), [`workload/router.go`](workload/router.go), [`workload/tcm.go`](workload/tcm.go) | Role-specific Pod/PVC |
| Labels / fingerprint | [`workload/meta/`](workload/meta/) | Shared with `config` |
| Recovery facade | [`workload/recovery_facade.go`](workload/recovery_facade.go) | Gates before config phase |

### `pipeline/` (~5 files)

See [`pipeline/README.md`](pipeline/README.md) for phase map and `PipelineOptions`.

## Architecture Enforcement

Layer boundaries are checked by [`make archlint`](../../Makefile) ([`.go-arch-lint.yml`](../../.go-arch-lint.yml)):

```text
product (tdb/tqe/tcs)  →  sdk + tt + bridge packages
sdk (kind-free)        ↛  product Kind
sdk-adapt, tt-multicr, tt-ctrl  — generic bridge islands (anyProjectDeps)
```

SDK **internal** layers (pipeline → workload/config) are documented here and in [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md), not split into 30 archlint components.

## Related Documents

| Document | Scope |
| --- | --- |
| [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) | Repo-wide contract, status rules, multi-CR model |
| [`docs/ADR_OPERATOR_SDK.md`](../../docs/ADR_OPERATOR_SDK.md) | ADR: placement rule, layer diagram |
| [`docs/ADR_GO_CONFIG.md`](../../docs/ADR_GO_CONFIG.md) | go-config render path |
| [`docs/ADR_CE_EE_LAYERS.md`](../../docs/ADR_CE_EE_LAYERS.md) | Config delivery CE vs EE |
