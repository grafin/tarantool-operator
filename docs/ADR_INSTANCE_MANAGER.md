# ADR: Instance Manager (CNPG-aligned)

Status: **accepted** (role/health + local restart shipped)  
Date: 2026-08-15  
Updated: 2026-08-16

## Context

`cntdb` manages Pod/PVC/Service without StatefulSet (CNPG object model). Scale pain remains if the central operator walks O(shards×replicas) on many events. CloudNativePG puts an **Instance Manager (PID 1)** in each Postgres pod for local lifecycle, probes, and **role**; the operator orchestrates.

## Decision

Storage and router pods run under **Instance Manager** (`tdb-im`) as PID 1 — the normal app pod shape, same idea as CNPG:

1. Supervise Tarantool (`/app/tarantooldb/tarantool`) with **local restart** on crash (exponential backoff) — avoid Pod recreate for transient exits.
2. HTTP probes for kubelet (`:8083`; readiness requires child alive + dial `POD_IP:3301`).
3. **Role/health:** poll `box.info.ro` via **go-tarantool iproto** (TLS-aware); expose `GET /role` and richer `GET /status` (child pid/restarts/alive). Operator `SyncObservedRoles` copies that into annotation `observed-role` and label `vshard-role` (election truth for upgrade/switchover) **once per reconcile**, with bounded parallel probes.
4. **Discover Job** is fallback only: if every Running storage pod already has `observed-role` from IM, stamp discover-generation and **skip** the Job.
5. **Not** responsible for: `tt cluster publish`, vshard bootstrap, backup/restore Jobs, TCM failover brain.

Operator keeps: Pod/PVC/Service/Job ensure, config publish, rebalance/upgrade, workloads fingerprint skip, **budgeted recreate** (1 delete/pass), **per-shard parallel ensure** (`--shard-parallelism` / chart `shardParallelism`, default `DefaultShardParallelism`). Multi-cluster throughput is leader-election + `max-concurrent-reconciles` (CNPG-style; one active manager). Operator replicas are HA only. No operator hard-cap on cluster/shard/RF counts.

## Wiring

Helm passes the operator image as `--instance-manager-image` (binary `/tdb-im` in that image). Init `install-tdb-im` copies it into an emptyDir; the tarantool container command is `/im/tdb-im -- … -- /app/tarantooldb/tarantool`. Pods that still lack that init are recreated (`lookupAppPod` reason `instance-manager`). Workloads fingerprint includes `im=<image>`.

## Consequences

- Commercial TDB image entrypoint path stays `/app/tarantooldb/tarantool`.
- No separate “bare tarantool” control path in the operator.
- Designated primary (replica index 0) is bootstrap only until IM observes election.
- Further CNPG parity: push more instance-local work into IM; keep central reconcile orchestration-only.
