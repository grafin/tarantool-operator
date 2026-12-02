# ADR: CE-only operator

Status: accepted

## Decision

- The operator targets Tarantool Community Edition only.
- File config delivery is the only delivery mode.
- `cmd/manager` is the only binary. It has no edition flag.

## Removed

- Centralized config delivery (etcd and Tarantool storage). It needs Tarantool Enterprise Edition.
- Config drift watch. It depends on centralized storage.
- Supervised failover. It needs Enterprise Edition components.
- TCM. It needs closed binaries.

## Validation

- Webhooks reject `spec.configStorage.etcd`, `.tarantool` and enabled `.integrity`.
- Webhooks reject `spec.configDelivery.type` other than empty or `file`.
- The rules live in `pkg/sdk/config/validate_ce.go`.
- The static topology observer is wired through `pipeline.Capabilities`.

See `docs/plans/2026-10-02-tarantool-ce-operator-design.md`.
