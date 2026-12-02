# Architecture (tdb-operator)

This is the **architectural contract** for the Go lifecycle operator.  
Operational how-to lives in [OPERATOR.md](OPERATOR.md). Product scenarios live in [USE_CASES.md](USE_CASES.md).

## 1. North star

Сontrol plane for Tarantool DB:

| Layer | Owns |
|-------|------|
| **Operator** (`cmd/manager`) | Desired-state orchestration: Pod / PVC / Service / Job / CronJob / ConfigMap / Secret (owned), status, webhooks |
| **Instance Manager** (`cmd/instance-manager`, `/tdb-im`) | PID 1 in **storage** and **router** pods: supervise Tarantool, kubelet probes (`:8083`) — see [ADR_INSTANCE_MANAGER.md](ADR_INSTANCE_MANAGER.md) |
| **Tarantool / TCM / etcd** | Data plane + failover brain (election); operator does **not** invent promote/fence/drain Jobs |

**Object model:** no StatefulSet as source of truth. Workloads are individual Pods with stable identity via labels (`instance`, `role`, `shard`, `replica`).

**Product path:** one lifecycle mode — `cntdb`.

## 2. Non-goals (platform / kube, not product)

Aligned with platform review (secrets / network / security boundaries):

- **No** Vault / Secrets Operator integration — native Kubernetes Secrets (`passwordSecretRef`); encryption at rest / Vault are cluster infra.
- **No** NetworkPolicy / Ingress management — operator creates **Services** for product access; policies and ingress are external.
- **No** product-side management of Kubernetes RBAC for tenant apps — operator SA/RBAC is install-time only.
- **No** invented Tarantool HA Jobs — chart-aligned APIs only.

## 3. Reconcile pipeline

Shared `pkg/sdk/pipeline` (TDB / TQE / TCS). Product controller builds `cluster.Handle` and calls `pipeline.Reconciler.Reconcile`.

```text
load CR → pause annotation?
  → finalizer
  → validate Spec (webhook + reconcile guard)
  → observe workloads + discover
  → 1. restore early (blocks until member Jobs done/failed)
  → 2. workloads ReconcileAll + recovery gates (PVC replace, pod bounce)
  → 3. config publish → restore-creds → bootstrap
  → 4. post: config restart → upgrade → rebalance → discover → backup (full-only)
  → 5. product addons (TDB: spaces+extrepl; TQE: gRPC; TCS: scheduler)
  → patch status + Ready invariants
```

Inside step 2 (`workload.ReconcileAll`): credentials → etcd → ConfigMap/Secret → storage → router → tcm → PDBs. When Ready and workloads fingerprint unchanged → skip ReconcileAll (30m resync).

**Rules:**

1. Spec is read-only for the controller (status is the write surface).
2. Never `Ready=True` with `status.unusablePVCs` or active rebalance.
3. Jobs inherit storage (then global) placement — same node pool as data PVCs.
4. Workloads fingerprint includes topology, images, volumes, TLS, password secret name, IM image.

## 4. Package ownership

| Package | Responsibility |
|---------|----------------|
| `operators/tdb/api/v1alpha1` | TDB CRD types (`TdbCluster`, group CRs); public product contract |
| `cmd/manager` | flags, manager, webhook registration (wires `operators/tdb`) |
| `cmd/instance-manager` | in-pod PID 1 binary |
| `operators/tdb/controller` | TDB reconcile entry: validate, status, failure catalog, watches → `pipeline` |
| `operators/tdb/adapt` | TDB CR graph → `cluster.Handle` (`Plat` / `Config` / `Ops` / hooks) |
| `operators/tdb/hooks` | TDB ProductHooks + ExtRepl ConfigAugmenter |
| `operators/tdb/validate` | CR Spec validation (webhook + reconcile guard) |
| `operators/tdb/{webhook,spaces,extrepl}` | Product admission + TDB addons |
| `pkg/sdk/pipeline` | Shared platform control loop (restore → workloads → config → post → addons) |
| `pkg/sdk/workload` | Materialize workloads via `*cluster.Handle` (`ReconcileAll` / Ensurer) |
| `pkg/sdk/config` | Config render/publish/bootstrap/restart (hooks-injected) |
| `pkg/sdk/network` | Managed Services + headless helpers |
| `pkg/sdk/recovery` | Pod bounce, PVC-replace |
| `pkg/sdk/ops` | Restore-early scaffold |
| `pkg/sdk/{topology,placement,jobs,tt,naming,meta}` | Kind-free platform leaf helpers |
| `pkg/sdk/{backup,instance}` | Full-only backup/restore + discover |
| `pkg/sdk/types` / `cluster` | Core `PlatformSpec` + `ConfigDesire` + `OpsDesire`; Handle |
| `pkg/sdk/api/common/v1alpha1` | Shared nested CRD types (Image, Persistence, ManagedServices, …) |
| `operators/tqe` / `operators/tcs` | hooks + adapt + controllers + addons + charts |
| `pkg/sdk/metrics` | Operator Prometheus metrics |

**SDK feature map (CNPG-style):** [`pkg/sdk/ARCHITECTURE.md`](../pkg/sdk/ARCHITECTURE.md) — CR / pipeline phase → package → entry points.

**Debt (accepted, tracked):** more nested types → common; optional `go.work` / split modules. See [SDK_SPEC.md](SDK_SPEC.md).

## 5. Packaging

| Artifact | Role |
|----------|------|
| `charts/tdb-operator` + `charts/tarantooldb` | Install for demos / any-kube / matrix |
| CRD | Shipped in operator chart templates (upgradeable); keep schemas in sync (`make verify-crd`) |

## 6. Security & access (product scope)

| Concern | Product does | Product does not |
|---------|--------------|------------------|
| Secrets | Reference + copy into owned Secret for Jobs/pods | Vault sync, rotation controllers |
| TLS | `spec.tarantool.tls` off / managed / BYO Secret | Cluster-wide cert policy |
| Users | `credentials` / `users` via SecretRef | Kubernetes RoleBindings for apps |
| Network | Role Services: headless DNS + optional `managedServices` (access/metrics/additional); TCM service | NetworkPolicy, Ingress, Gateway |
| Images | Non-root chart defaults, PSS Restricted on operator | Customer image build pipeline |

## 7. Status contract

Machine-readable:

- `status.phase`, `status.conditions` (`Ready`, `Progressing`, `Degraded`, …)
- `status.failure` `{reason, message, fix, objectKind, objectName}` — see `fixCatalog` / [TROUBLESHOOTING.md](TROUBLESHOOTING.md)
- Fingerprints: topology, workloads applied, restore/extrepl done annotations

## 8. Decision log

| ADR | Status |
|-----|--------|
| [ADR_INSTANCE_MANAGER.md](ADR_INSTANCE_MANAGER.md) | accepted — IM is how storage/router pods run |
| [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md) | accepted — multi-product SDK; TDB manager covers Tarantool+TDB; see [SDK_SPEC.md](SDK_SPEC.md) |
| [ADR_GENERIC_BRIDGES.md](ADR_GENERIC_BRIDGES.md) | accepted — CR→Handle bridges (`sdk-adapt`, `tt/multicr`); Kind-free SDK merge |

Further ADRs should be added for: spaces beyond name/engine, observability pack (ServiceMonitor).
Resource classes, pod annotation passthrough (`templateAnnotations` / `podAnnotations`), and
managed Services (`spec.managedServices`: router access / headless / metrics / additional) are in the CR.

## 9. Maturity snapshot

**Shipped:**

- Single lifecycle mode (`cntdb`).
- Multi-product SDK (`pkg/sdk`) + `operators/{tdb,tqe,tcs}`; TDB/TQE/TCS call `pkg/sdk/pipeline`.
- Full-only scheduled backup (`boxBackup`); legacy hot-memtx / replica-cold / walContinuous modes removed from reconcile.

**Still thick (intentional product surface):**

- Fat Spec (TLS variants, scale policies, managed services, …).
- Runbooks stronger than ADR series — this file is the contract; grow ADRs when behavior forks.

When in doubt: **one way to run a cluster**, chart-aligned APIs, CNPG object model, IM in app pods.

## 10. Multi-CR model

Product clusters are a **CR graph** synced into platform `TtCluster` + `TtReplicaset`. See [ADR_TDB_MULTI_CR_MIGRATION.md](ADR_TDB_MULTI_CR_MIGRATION.md).

```text
Helm cluster chart
  → Product CRs     TdbCluster / TqeCluster / TcsCluster  (+ group CRs)
  → Platform CRs    TtCluster + TtReplicaset (same name / group)
  → pkg/sdk/pipeline on aggregated cluster.Handle
```

| Layer | Package / CR | Role |
|-------|----------------|------|
| **L0** Helm | `charts/tarantool-*` | values → product + group manifests |
| **L1** API | `operators/{tdb,tqe,tcs,tt}/api` | product + platform Kind'ы |
| **L2** Admission | webhooks + `edition/admission` | CE/EE delivery modes, config schema |
| **L3** Product ctrl | `TdbClusterReconciler`, … | product → `TtCluster` + **pipeline** |
| **L4** Platform | `TtClusterReconciler` (status mirror), `TtReplicasetReconciler` | aggregate status; Pods/PVC/Svc via replicaset |
| **L5–L7** Config | `pkg/sdk/config/goconf`, `delivery/*` | build, publish, drift |
| **L8** Runtime | `iproto`, `discovery`, `observe/*` | reload, watch, enqueue |
| **L9–L10** Ops | `TdbBackup*`, `pkg/sdk/backup` | backup/restore Jobs |
| **Edition** | `pkg/sdk/edition/{ce,ee}` | CE file-only delivery; EE centralized |

**Release:** [RELEASE_GATE.md](RELEASE_GATE.md).
