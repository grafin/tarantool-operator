# Operator runbook (cntdb)

Go lifecycle controller for commercial Tarantool DB. Chart-aligned TDB APIs only — no invented promote/fence/drain Jobs.

> **Охват:** этот runbook — **TarantoolDB** (`TdbCluster` + group CRs). TQE/TCS: отдельные manager и CR (`operators/tqe`, `operators/tcs`); установка — [COOKBOOK.md](COOKBOOK.md). Общая архитектура — [ARCHITECTURE.md](ARCHITECTURE.md).

**Product CR graph:** `TdbCluster` + `TdbStorage` + `TdbRouters` (+ ops CRs `TdbBackup`, `TdbRestore`; full backup on `TdbCluster.spec.backup`). CE overlay: [ce.yaml](../charts/tarantooldb/examples/ce.yaml) (`configDelivery.type: file`).

**Architecture contract:** [ARCHITECTURE.md](ARCHITECTURE.md) (pipeline, package ownership, non-goals). This file is the ops runbook.

## Credentials

`spec.tarantool.credentials.clientUser` must use **passwordSecretRef** (Secret key). Plaintext `password` in Spec is rejected. The controller copies into owned `{instance}-tdb-credentials` for Jobs (`TT_USER` / `TT_PASSWORD` / `routerUri`). ConfigMap `config.yml` keeps only `{{ context.*_password }}` placeholders (pod env from Secrets). TCM config is Secret `{instance}-tcm-config`, not ConfigMap.

## Scale (CNPG-aligned)

Target architecture mirrors CloudNativePG:

| Layer | Role |
|-------|------|
| Operator | Orchestrates Pod/PVC/Service/Job; skips full `ReconcileAll` when workloads fingerprint matches |
| Instance Manager | PID 1 in storage/router — probes (`:8083`), supervise Tarantool ([ADR](ADR_INSTANCE_MANAGER.md)) |

**Operator hygiene (shipped):**

- Annotation `tarantool.example.org/workloads-fingerprint` — last applied workloads digest (topology, images, volumes, TLS, password secret name, IM image).
- When Ready and fingerprint matches → skip `ReconcileAll` (metric `tarantooldb_reconcile_skip_total{reason="workloads_unchanged"}`); Ready requeues every **30m** for drift catch.
- On Spec change: pods stamped with `instance-workloads-fp`; already-current pods are skipped. Spec-driven **recreates are budgeted (1 delete per reconcile**, replicas before primaries); CR fingerprint is stamped only when the roll finishes (`workloads_budget` skip + `RollingWorkloads`).
- Pod watches enqueue only on phase / deletion / key label changes (not every container-ready RV).
- `mapPod` uses a field index on `TdbCluster` instance (fallback full NS list if index unavailable).
- `--max-concurrent-reconciles` (chart `maxConcurrentReconciles`, default **10** — same idea as CNPG). Throughput for many CRs; raise with lifecycle CPU/RAM.
- `--shard-parallelism` (chart `shardParallelism`, default **4**) — concurrent storage-shard ensure workers inside one reconcile.
- Lifecycle `replicaCount` ≥2 = **HA only** (leader election); not horizontal reconcile scale.
- Instance Manager (`tdb-im`): local child restart, kubelet probes, `GET /role` + `/status`; operator syncs `observed-role` / `vshard-role` **once per reconcile** (parallel probes). Discover Job is skipped when IM already covers storage.
- Spec recreates stay budgeted (1 delete/pass). No operator hard-cap on clusters/shards/RF.

## Reconcile mode

Product mode is **`cntdb`** (Pod/PVC/Service ownership in the Go controller).

## Owns

Controller watches / owns:

- Pod, PersistentVolumeClaim, Service
- Job, CronJob, ConfigMap

Ops Jobs/CronJobs (backup, restore, bootstrap, publish, spaces, rebalance, discover) inherit **storage** `nodeSelector`/`tolerations`/`affinity`, falling back to tarantool **global** placement — same pool as storage PVC mounts. No separate `spec.jobs` scheduling API.

## Ready (role-based)

Ready requires expected storage + router + etcd Ready (and TCM if enabled; TCM count is `spec.tarantool.tcm.replicaCount`, default 1). Invariants:

- Never `Ready=True` with non-empty `status.unusablePVCs`
- Never `Ready=True` while rebalance phase/condition is active

## Scale-down

| Policy | Behavior |
|--------|----------|
| `Forbid` (default) | Surplus storage pods kept; status `scaleDownBlocked` |
| `Force` | Surplus deleted; config republish + rebalance via `tt replicaset vshard bootstrap` |

Annotation override: `allow-scale-down=true` (same effect as Force for the gate).

## PVC retention on CR delete

| `spec.pvcRetention` | Behavior |
|---------------------|----------|
| `retain` (default) | Strip ownerRefs so PVCs survive |
| `delete` | Allow GC with the cluster |

## Rolling upgrade / switchover

- Order: replicas first, designated primaries last (`replica` index 0 or `vshard-role` label).
- One pod per reconcile; **quorum** preserved in each shard (RF>1).
- Before deleting a storage **primary** (RF>1): wait for another **Ready** peer in the shard with `upstream.status == follow` (iproto probe when credentials are available).
- `primaryUpdateMethod=restart` (default): demote before primary delete is best-effort.
- `primaryUpdateMethod=switchover`: demote before primary delete is required (errors block delete).
- New leader comes from Tarantool `replication.failover: election` — no `box.ctl.promote` / fencing Jobs.
- Storage **preStop** (election): `box.ctl.demote()` via admin unix socket, then iproto fallback (`TT_ADMIN_CRED`).

## App config restart

After `tt cluster publish`, router/storage pods are rolled when restart-required knobs change:

- **memtx decrease** (Tarantool cannot shrink `memtx_memory` dynamically)
- **wal_mode** change (not dynamic)

Memtx **increase** updates the pod annotation only (live apply via etcd). Publish fingerprint includes all portal app knobs so live_update republishes even without topology change.

## Spaces

Job applies **name/engine** only (`box.schema.space.create`). Indexes/format/grants are API-reserved, not applied.

## Webhooks

- Validating: RF/shards/etcd constraints, etc.
- Mutating: defaults on create.
- Helm package: Secret via **genCA** (lookup on upgrade) or `webhook.certManager=true` → Issuer + Certificate + CA inject; Service + VWC/MWC.
- Optional `webhook.url` for environments where apiserver cannot reach ClusterIP (minikube `hostNetwork`).
- `failurePolicy: Fail` for both configs.

## Break-glass

Annotate CR:

```yaml
metadata:
  annotations:
    tarantool.example.org/reconciliationLoop: disabled
```

Controller sets phase `ReconcilePaused` and stops mutating the cluster.

## Metrics

Lifecycle manager exposes operator metrics on HTTPS `:8443` with authn/authz
(controller-runtime `FilterProvider`: TokenReview + SubjectAccessReview).
Scrapers need a token and `*-metrics-reader` ClusterRole binding. See [COOKBOOK.md](COOKBOOK.md#metrics-tdb-operator).

## Related

- [COOKBOOK.md](COOKBOOK.md) — helm/kubectl recipes
- [USE_CASES.md](USE_CASES.md)
- [BACKUP_RESTORE.md](BACKUP_RESTORE.md)
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md) — Failure clarity: symptom → where → fix
- Source of truth: this repository
