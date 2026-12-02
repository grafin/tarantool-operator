# Data-matrix e2e (manual only — **not in CI**)

Real kube + Helm. Multi-product layout:

| Path | Role |
|------|------|
| `harness/` | Shared `Product` + helpers (`//go:build matrix`) |
| `tdb/` | TDB multi-CR matrix (`TdbCluster`) + `values/` |
| `tnt/` | Plain Tarantool (`tarantool-sample`, `TdbCluster`) + `values/` |
| `tqe/` | TQE multi-CR (`TqeCluster`) + `values/` |
| `tcs/` | TCS multi-CR (`TcsCluster`) + `values/` |
| `charts/` | MinIO + fixtures (shared) |

Live stdout:
- `==> ▸ …` — что делаем и зачем (по-русски)
- `+ …` — streamed helm/kubectl/docker
- `…` — wait/poll

Tests are **`t.Parallel()`-safe**: each case owns NS/MinIO/fixtures and cleans up.

```bash
export KUBE_CONTEXT=docker-desktop USE_LOCAL_OPERATOR=1
make e2e-matrix-one PKG=tdb RUN=Test_1x1
make e2e-matrix-one PKG=tnt RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
make e2e-matrix                                    # tdb + tnt + tqe + tcs
make e2e-matrix-one PKG=tqe RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_TLS_3x1
make e2e-matrix-one PKG=tqe RUN=Test_TLS_3x1
make e2e-matrix-one PKG=tcs RUN=Test_FullLifecycle
```

Shared once **per product** (`sync.Once` map): kube context → pull images → rebuild operator + webhook.  
TDB/TNT share `tdb-operator`; `secretNamespaces` keyed by operator install and updated under a mutex as cases register NS.

## TDB tests (`test/matrix/tdb`)

| Test | Scope |
|------|-------|
| `Test_1x1` | fresh 1×1 seed + assert |
| `Test_1x3` | 1×3 topology seed + assert |
| `Test_Scale` | 1×1 → HA 2×2 → scale 3×2 |
| `Test_Backup` | box backup 1×1 only |
| `Test_Restore` | seed → backup → restore NS |
| `Test_TLS` | TLS-born 1×1 |
| `Test_TLS_3x1` | TLS-born 1×3 |
| `Test_PVCReplace` | 1×3 + pvc-replace |
| `Test_PodRecovery` | 1×3 + chaos RO/RW |
| `Test_FullLifecycle` | HA/scale/pause/config/image/resources/users/webhook/extrepl (no backup/restore/pvc/pod-recovery) |

Config = Helm + `tdb/values/*`. Backup/restore values kept for `Test_Backup` / `Test_Restore`.

## TNT tests (`test/matrix/tnt`)

Plain Tarantool via `charts/tarantool-sample` (same Kind + `tdb-operator` as TDB; empty roles in `config.groups`, etcd prefix `/tnt`).

| Test | Scope |
|------|-------|
| `Test_1x1` | fresh 1×1 seed + assert |
| `Test_1x3` | 1×3 topology seed + assert |
| `Test_Scale` | 1×1 → 2×2 |
| `Test_Backup` | box backup 1×1 only |
| `Test_Restore` | seed → backup → restore NS |
| `Test_TLS` | TLS-born 1×1 |
| `Test_PVCReplace` | 1×3 + pvc-replace |
| `Test_PodRecovery` | 1×3 + chaos RO/RW |
| `Test_FullLifecycle` | 1×1 → scale 2×2 |

App image defaults same as TDB (`APP_*` / `TNT_APP_*` overrides).

## TQE tests (`test/matrix/tqe`)

| Test | Scope |
|------|-------|
| `Test_1x1` | fresh 1×1 seed + assert |
| `Test_1x3` | 1×3 topology seed + assert |
| `Test_Scale` | 1×1 → 2×2 |
| `Test_Backup` | box backup 1×1 only |
| `Test_Restore` | seed → backup → restore NS |
| `Test_TLS` | TLS-born 1×1 |
| `Test_TLS_3x1` | TLS-born 1×3 |
| `Test_PVCReplace` | 1×3 + pvc-replace |
| `Test_PodRecovery` | 1×3 + chaos RO/RW |
| `Test_FullLifecycle` | 1×1 → scale 2×2 → gRPC producer/consumer |

Webhook disabled in harness (no cert setup). App image defaults: `registry-gitlab…/message-queue-ee:v3.6.0`.

## TCS tests (`test/matrix/tcs`)

| Test | Scope |
|------|-------|
| `Test_1x1` | fresh 1×1 seed + assert |
| `Test_1x3` | 1×3 topology seed + assert |
| `Test_Scale` | 1×1 → 2×2 |
| `Test_Backup` | box backup 1×1 only |
| `Test_Restore` | seed → backup → restore NS |
| `Test_TLS` | TLS-born 1×1 |
| `Test_PVCReplace` | 1×3 + pvc-replace |
| `Test_PodRecovery` | 1×3 + chaos RO only (manual failover product) |
| `Test_FullLifecycle` | 1×1 → scale 2×2 → scheduler manualLeaders |

Webhook disabled in harness. App image defaults: `registry-gitlab…/tarantool_column_store:release-1.3.1`.

Matrix waits on product cluster CR kinds: `tdbcluster`, `tqecluster`, `tcscluster`.

## App images (GitLab Container Registry)

Login once (PAT / deploy token):

```bash
echo "$GITLAB_TOKEN" | docker login registry-gitlab.corp.mail.ru -u oauth2 --password-stdin
export APP_REGISTRY_PASSWORD="$GITLAB_TOKEN"   # matrix harness also logs in
```

| Product | Repository | Latest used |
|---------|------------|-------------|
| TDB / TNT | `…/tarantool/tdb/tarantooldb/tarantooldb` | `3.2.0` |
| TQE | `…/tarantool/cdc/v9/tarantool-cdc/message-queue-ee` | `v3.6.0` |
| TCS | `…/tarantool/tcs/tcs/tarantool_column_store` | `release-1.3.1` |

Build from Customer Zone `tar.gz`/`rpm`: see [`distro/`](distro/).

Overrides: `APP_*`, `TQE_APP_*`, `TCS_APP_*`, `TNT_APP_*`.