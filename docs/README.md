# Документация tdb-operator

Репозиторий — **multi-product SDK** + четыре продуктовые линейки. Начните отсюда.

## Четыре приложения

| Продукт | CR Kind | Установка (charts) | Код |
|---------|---------|-------------------|-----|
| **TarantoolDB** | `TdbCluster` + group CRs | `tdb-operator` + `tarantooldb` | `operators/tdb` |
| **Plain Tarantool** | `TdbCluster` (тот же) | `tdb-operator` + `tarantool-sample` | тот же manager, другой chart |
| **Queue Enterprise (TQE)** | `TqeCluster` + group CRs | `tqe-operator` + `tarantool-queue` | `operators/tqe` |
| **Column Store (TCS)** | `TcsCluster` + group CRs | `tcs-operator` + `tarantool-columnstore` | `operators/tcs` |

Общая платформа (workloads, publish, backup) — `pkg/sdk`. Порядок pipeline — [SDK_SPEC.md](SDK_SPEC.md).

---

## Куда идти

| Задача | Документ | Охват |
|--------|----------|-------|
| **Поставить в kube** (kubeconfig, helm, образы) | [COOKBOOK.md](COOKBOOK.md) | **все 4**; проверка: `make cookbook-verify` |
| **VKCS stand** (bastion, dp-repo, tolerations) | [STAND.md](STAND.md) | `bash scripts/stand-test-all.sh` |
| Зачем / capabilities | [USE_CASES.md](USE_CASES.md) | **TDB** §1–16 + **TQE/TCS** §18–19 + values в каждом пункте |
| Runbook (Ready, scale, upgrade) | [OPERATOR.md](OPERATOR.md) | **TDB** |
| On-call / `status.failure` | [TROUBLESHOOTING.md](TROUBLESHOOTING.md) | **TDB** + **TQE/TCS** § |
| Backup / restore | [BACKUP_RESTORE.md](BACKUP_RESTORE.md) | **TDB** API (TQE/TCS — тот же SDK, другой CR) |
| External replication | [EXTERNAL_REPLICATION.md](EXTERNAL_REPLICATION.md) | **TDB** only |
| Архитектура / package map | [ARCHITECTURE.md](ARCHITECTURE.md) | **все продукты** |
| SDK Handle + pipeline | [SDK_SPEC.md](SDK_SPEC.md) | **все продукты** |
| ADR: SDK multi-product | [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md) | design |
| ADR: Central config (go-config) | [ADR_GO_CONFIG.md](ADR_GO_CONFIG.md) | accepted; delivery in multi-CR ADR |
| ADR: Instance Manager | [ADR_INSTANCE_MANAGER.md](ADR_INSTANCE_MANAGER.md) | storage/router pods (TDB, TQE) |
| ADR: CE / EE по слоям | [ADR_CE_EE_LAYERS.md](ADR_CE_EE_LAYERS.md) | delivery, observe, edition wiring |
| Release gate | [RELEASE_GATE.md](RELEASE_GATE.md) | `make release-gate` |

Charts reference: [../charts/README.md](../charts/README.md). Matrix e2e: [../test/matrix/README.md](../test/matrix/README.md).

---

## Типичные роли

**Хочу поднять TQE в stage-кластере** → [COOKBOOK.md § Все приложения → TQE](COOKBOOK.md#queue-enterprise-tqe).

**Хочу понять, почему не Ready** → [TROUBLESHOOTING.md](TROUBLESHOOTING.md) — TDB (`kubectl get tdb`) или [§ TQE/TCS](TROUBLESHOOTING.md#tqe--tcs).

**Зачем TQE gRPC / TCS scheduler** → [USE_CASES.md §18–19](USE_CASES.md#18-queue-enterprise-tqe).

**Хочу добавить продуктовый addon** → [SDK_SPEC.md](SDK_SPEC.md) + `operators/<product>/addons`.
