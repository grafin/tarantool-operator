# pkg/sdk/config

Config render, publish, bootstrap, restart, and delivery for all products. Entry from [`pipeline`](../pipeline/config.go).

## Subdomains

| Area | Files / packages | Entry points |
| --- | --- | --- |
| **Render** | `render.go`, `goconf/`, `goconf.go` | `RenderConfigYAML`, `MarshalGoconfYAML` |
| **Publish** | `publish.go`, `publish_storage.go`, `publish_etcd.go` | `ReconcileConfigPublish` |
| **Delivery** | `delivery/file/` (CE), `delivery/centralized/` (EE) | `delivery.Reader`, etcd/tarantool publishers |
| **Bootstrap** | `bootstrap.go` | `ReconcileBootstrap` — vshard bootstrap Job |
| **Restart** | `restart.go`, `restart/reload.go` | post-publish instance reload |
| **Topology** | `topology_*.go`, `hierarchy_merge.go` | native config → `TopologySpec` / hierarchy |
| **Collectors** | `collectors_product.go`, `collectors_credentials.go`, `collectors_computed.go` | hooks → computed config fields |
| **Fingerprints** | `fingerprint.go`, `drift.go`, `stable_digest.go` | publish/skip decisions |
| **Validation** | `validate.go`, `schema.go`, `validate_product.go` | runtime + admission helpers |
| **Cluster CM/Secret** | `publish.go` (top), `credentials_publish.go` | owned ConfigMap / Secret materialization |

## Dependencies

- **`cluster.Handle`** + **`types.ProductHooks`** — all public reconcile APIs take Handle.
- **`workload/meta`** — shared workload/config label keys (documented coupling; do not import other `workload` packages from new code).

## Related

- [`../ARCHITECTURE.md`](../ARCHITECTURE.md) — full feature table
- [`../../docs/ADR_GO_CONFIG.md`](../../docs/ADR_GO_CONFIG.md) — go-config path
- [`../../docs/ADR_CE_EE_LAYERS.md`](../../docs/ADR_CE_EE_LAYERS.md) — delivery modes
