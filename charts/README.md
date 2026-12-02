# Standalone Helm charts

Charts for smoke-testing operator capabilities on kind or any kube:

| Chart | Installs |
|-------|----------|
| [`tdb-operator`](tdb-operator/) | CRD + lifecycle Deployment + RBAC (TDB / plain Tarantool) |
| [`tarantooldb`](tarantooldb/) | TDB multi-CR chart (`TdbCluster` + `TdbStorage` + `TdbRouters`) |
| [`tarantool-sample`](tarantool-sample/) | Same CR Kind with **plain Tarantool** sample defaults (empty roles in `config.groups`) |
| [`tqe-operator`](tqe-operator/) | CRD + TQE manager Deployment + RBAC |
| [`tarantool-queue`](tarantool-queue/) | TqeCluster CR (queues + optional gRPC addons) |
| [`tcs-operator`](tcs-operator/) | CRD + TCS manager Deployment + RBAC |
| [`tarantool-columnstore`](tarantool-columnstore/) | TcsCluster CR (storage-only + scheduler) |

## Library charts (shared templates)

Not installable alone — pulled in as Helm dependencies:

| Library | Used by | Provides |
|---------|---------|----------|
| [`tarantool-base-operator`](tarantool-base-operator/) | `tdb-operator`, `tqe-operator`, `tcs-operator` | SA, ClusterRole, CRD install, manager Deployment, webhook stack (`tarantool-base-operator.*`) |
| [`tarantool-base-app`](tarantool-base-app/) | `tarantooldb`, `tarantool-sample`, `tarantool-queue`, `tarantool-columnstore` | Labels/naming, client password Secret, jobs RBAC |

After editing a library chart or `Chart.yaml` dependencies, refresh vendored tgz + lock files:

```bash
make charts-deps
```

`make charts-lint` runs `charts-deps` first so CI works offline with committed `charts/*/charts/*.tgz`.

`tarantooldb` / `tarantool-sample` render multi-CR manifests via `templates/multicr.yaml`. Product CR bodies for queue/columnstore stay in their own charts — not in `tarantool-base-app`.

`tarantooldb` / `tarantool-sample` pair with `tdb-operator` (one manager, two Spec products).
TQE and TCS each have a dedicated manager binary (`cmd/tqe-manager`, `cmd/tcs-manager`).

## Quick start

Пошаговая установка в kind / minikube / удалённый kube — **[docs/COOKBOOK.md](../docs/COOKBOOK.md)**.

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=my-cluster
kubectl config use-context "$KUBE_CONTEXT"
./scripts/charts-kind-install.sh
```

Или вручную:

```bash
helm upgrade --install tdb-op ./charts/tdb-operator -n tdb-system --create-namespace \
  --set rbac.secretNamespaces[0]=tdb-demo
helm upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace
```

## Feature matrix (`charts/tarantooldb/values.yaml`)

`values.yaml` is a **full reference** with the same section layout on every product chart (`tarantooldb`, `tarantool-sample`, `tarantool-queue`, `tarantool-columnstore`):

| Area | Examples |
|------|----------|
| `app` / identity | `name`, `namespace`, `nameOverride`, `fullnameOverride` |
| Images / `global.imageRegistry` / `jobsImage` | registry overrides |
| Credentials | `clientPasswordSecret` (+ `credentials.users` on TDB) |
| Topology | `config.groups.*.replicasets/instances` |
| `config.global` | log, memtx, wal, buckets, checkpoints, replication.failover |
| `storage.*` / `router.*` / `etcd.*` | persistence (`storage.persistence.dataSize`), resources, scheduling |
| `tls` / `tcm` | TLS, UI |
| `spaces` / `backup.*` / `restore` | TDB only: schema Job + box backup + restore |
| `queues` / `grpc` | TQE only |
| `scheduler` / `command` | TCS only |
| `observability` / `managedServices` / `podRecovery` | Prometheus + Services + recovery |
| Policies | `pvcRetention`, `scaleDownPolicy`, `primaryUpdateMethod` |

### Observability (`observability` in product chart values)

One switch for Prometheus integration; operator still creates resources in layers (metrics Service → ServiceMonitor → PrometheusRule).

| Scenario | Values |
|----------|--------|
| Off (default) | `observability.enabled: false` |
| External/static Prometheus | `observability.enabled: true`, `serviceMonitor: false`, `prometheusRule: false` → `{name}-metrics` Service only |
| kube-prometheus-stack | `observability.enabled: true` (ServiceMonitor + PrometheusRule default on) |
| Metrics only, no alerts | `observability.enabled: true`, `prometheusRule: false` |

Legacy `managedServices.metrics` / `serviceMonitor` / `prometheusRule` toggles still work if set explicitly.

Safe defaults keep optional features **off**. Overlays: `examples/`. Install walkthrough: **[docs/COOKBOOK.md](../docs/COOKBOOK.md)**. Capabilities map: [docs/USE_CASES.md](../docs/USE_CASES.md).

## CRD install + upgrade

CRDs are applied from `files/crds/` via `templates/crd.yaml` (values `crds.install`, default `true`). That way **`helm upgrade` updates the CRD**, unlike Helm’s special `crds/` folder (install-only).

`crds.keep: true` sets `helm.sh/resource-policy: keep` so `helm uninstall` does not delete the CRDs (and wipe all `TdbCluster` / `TtCluster` CRs).

After `make generate` (emits TDB + TQE + TCS CRDs):

```bash
make charts-sync-crd
```

Out-of-band apply (when `crds.install=false`):

```bash
make charts-apply-crd
```

### TQE / TCS quick start

```bash
docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .
helm upgrade --install tqe-op ./charts/tqe-operator -n tqe-system --create-namespace
helm upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace

docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .
helm upgrade --install tcs-op ./charts/tcs-operator -n tcs-system --create-namespace
helm upgrade --install demo ./charts/tarantool-columnstore -n tcs-demo --create-namespace
```

### One-time adopt (upgrading from older chart that used `crds/`)

If the CRD was installed by Helm’s install-only `crds/` path, the first upgrade that manages it via templates may fail with ownership errors. Annotate once, then upgrade:

```bash
RELEASE=tdb-op
NS=tdb-system
kubectl annotate crd tdbclusters.tarantool.example.org \
  meta.helm.sh/release-name="$RELEASE" \
  meta.helm.sh/release-namespace="$NS" --overwrite
kubectl label crd tdbclusters.tarantool.example.org \
  app.kubernetes.io/managed-by=Helm --overwrite
helm upgrade "$RELEASE" ./charts/tdb-operator -n "$NS"
```

## Registry defaults

Chart defaults use short names (`tdb-operator:dev`, `tarantooldb:dev`, `tarantool-tt:dev`) for kind. For stage registry:

```bash
helm upgrade --install tdb-op ./charts/tdb-operator -n tdb-system --create-namespace \
  --set image.repository=registry.example/…/tarantooldb-operator-0.1.0-redos8 \
  --set image.tag=v0.1.0 \
  --set jobsImage.repository=registry.example/…/tarantool-tt-2.14.0-redos8 \
  --set jobsImage.tag=v0.1.0
```
