# TCS operator (Tarantool Column Store)

Product package for Column Store. Platform from `pkg/sdk`; product owns Kind, storage-only + manual failover hooks, command Mutator, scheduler addon.

## Layout

```text
operators/tcs/
  api/v1alpha1/     TcsCluster Spec
  adapt/            CR graph → Handle + AppCommandMutator (pkg/sdk/adapt)
  hooks/            aggregator roles + manual failover defaults
  addons/           scheduler Deployment :9999
  controller/       pipeline + workloads + scheduler
cmd/tcs-manager/    dedicated manager binary
charts/tcs-operator + charts/tarantool-columnstore
```

## Product vs SDK

| In SDK | In TCS only |
|--------|-------------|
| storage/etcd Ensure* (router off) | aggregator + etcd_stateboard roles |
| config publish/bootstrap/restart + upgrade/discover | aggregator + etcd_stateboard roles |
| backup/restore (no vshard rebalance) | AggregatorSchema roles_cfg |
| | container Command mutator |
| | scheduler Deployment |

## Install

```bash
docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .
helm upgrade --install tcs-op ./charts/tcs-operator -n tcs-system --create-namespace
helm upgrade --install demo ./charts/tarantool-columnstore -n tcs-demo --create-namespace
```

Fake-client contract: `test/e2e/tcs_pipeline_test.go` (adapt → pipeline → scheduler addon).

## Still open (→ production)

- [x] Matrix e2e (`test/matrix/tcs`) — 9 cases; FullLifecycle = scheduler + manualLeaders; PodRecovery = RO-only
- [x] Admission webhook, full pipeline lifecycle, scheduler Service
- [x] Cluster chart: credentials + jobs-rbac + password secrets
