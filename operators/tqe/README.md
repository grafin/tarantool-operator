# TQE operator (Tarantool Queue Enterprise)

Product package for Queue Enterprise. Platform workloads come from `pkg/sdk`; this tree owns Kind, hooks, adapt, gRPC addons, controller.

## Layout

```text
operators/tqe/
  api/v1alpha1/     TqeCluster Spec (platform + queues + grpc)
  adapt/            CR graph → Handle (Plat/Config/Ops/Hooks/Product)
  hooks/            ProductHooks + defaults
  addons/           gRPC Producer/Consumer STS
  controller/       pipeline + workloads + addons
cmd/tqe-manager/    dedicated manager binary
charts/tqe-operator + charts/tarantool-queue
```

## Product vs SDK

| In SDK | In TQE only |
|--------|-------------|
| etcd/storage/router/tcm Ensure* | Queues → roles_cfg |
| config publish/bootstrap/restart | ExtraUsers producer/consumer |
| upgrade + rebalance + discover | gRPC Producer/Consumer STS |
| | consumerCapacity math |

## Install

```bash
docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .
helm upgrade --install tqe-op ./charts/tqe-operator -n tqe-system --create-namespace
helm upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace
```

Fake-client contract: `test/e2e/tqe_pipeline_test.go` (adapt → pipeline → gRPC addons).

## Still open (→ production)

- [x] Matrix e2e (`test/matrix/tqe`) — 9 cases; FullLifecycle enables gRPC producer/consumer
- [x] Admission webhook, full pipeline lifecycle, gRPC passwords
- [x] Cluster chart: credentials + jobs-rbac + password secrets
