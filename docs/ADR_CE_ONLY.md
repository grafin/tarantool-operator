# ADR: CE-only operator

Status: accepted

## Decision

- The operator targets Tarantool Community Edition only.
- File config delivery is the only delivery mode.
- `cmd/manager` is the only binary. It has no edition flag.

## Removed

- Centralized config delivery (etcd and Tarantool storage). It needs Tarantool Enterprise Edition.
- Config drift watch, config integrity signing and etcd discovery. They depend on centralized storage.
- Config delivery pod environment for etcd and `config.storage` (`TT_CONFIG_ETCD_*`, `TT_CONFIG_STORAGE_*`).
- Supervised failover. It needs Enterprise Edition components.
- TCM. It needs closed binaries.

## Validation

- Webhooks reject `spec.configDelivery.type` other than empty or `file`.
- Webhooks require `spec.configStorage.file` on `TdbCluster`.
- The rules live in `pkg/sdk/config/validate_ce.go`.
- The fields `configStorage.etcd`, `.tarantool` and `.integrity` no longer exist in the API. The API server prunes them and the webhook cannot see them.
- kubectl 1.27 and later reject unknown fields by default (`--validate=strict`). Older clients and `--validate=false` drop them silently.
- A `TdbCluster` stored with `configStorage.etcd` reads back as `configStorage: {}` after pruning. The webhook then rejects every update to it, including removing the finalizer. Before upgrading, edit such an object to `configStorage: {file: {}}` or delete it.

See `docs/plans/2026-10-02-tarantool-ce-operator-design.md`.
