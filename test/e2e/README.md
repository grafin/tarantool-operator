# e2e

| Suite | Command | Needs |
|-------|---------|--------|
| Operator contracts (fake client) | `make e2e` | go |
| Kind wiring | `make e2e-kind` | kind, kubectl, go (SKIP if kind missing) |

## Fake suite (`src/test/e2e`)

- STS → cntdb cutover scales matching STS to 0
- Upgrade deletes replica before primary
- `scaleDownPolicy=Forbid` keeps surplus storage pods
- Spaces Job uses `box.schema.space.create` only
- Mutating webhook defaults
- tt scripts aligned with chart (`tt replicaset vshard bootstrap`, `tt cluster publish`, backup/restore)
- Backup CronJob `{instance}-backup-box` (and optional `-hot-memtx` / `-replica-cold` / `-wal`) from `spec.backup`
- Restore Job `{instance}-restore-{generation}`; fingerprint skips re-run

## Kind (`test/e2e/kind.sh`)

Runs local `src/bin/manager` against a kind API server (no Tarantool image pull):

1. `make build`
2. kind cluster + apply `fixtures/crd.yaml`
3. manager `--reconcile-mode=cntdb`
4. apply `fixtures/cluster.yaml`
5. assert `status.mode=cntdb` (+ best-effort Secret/Jobs)

`KEEP=1 make e2e-kind` leaves the cluster for debugging.
