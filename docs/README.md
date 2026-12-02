# Документация tdb-operator

Репозиторий — **multi-product SDK** + продуктовые линейки. Начните отсюда.

## Приложения

| Продукт | CR Kind | Установка (charts) | Код |
|---------|---------|-------------------|-----|
| **TarantoolDB** | `TdbCluster` + group CRs | `tdb-operator` + `tarantooldb` | `operators/tdb` |
| **Plain Tarantool** | `TdbCluster` (тот же) | `tdb-operator` + `tarantool-sample` | тот же manager, другой chart |

Общая платформа (workloads, publish, backup) — `pkg/sdk`. Порядок pipeline — [SDK_SPEC.md](SDK_SPEC.md).

---

## Куда идти

| Задача | Документ | Охват |
|--------|----------|-------|
| **Поставить в kube** (kubeconfig, helm, образы) | [COOKBOOK.md](COOKBOOK.md) | **все приложения**; проверка: `make cookbook-verify` |
| **VKCS stand** (bastion, dp-repo, tolerations) | [STAND.md](STAND.md) | `bash scripts/stand-test-all.sh` |
| Зачем / capabilities | [USE_CASES.md](USE_CASES.md) | **TDB** §1–16 + values в каждом пункте |
| Runbook (Ready, scale, upgrade) | [OPERATOR.md](OPERATOR.md) | **TDB** |
| On-call / `status.failure` | [TROUBLESHOOTING.md](TROUBLESHOOTING.md) | **TDB** |
| Backup / restore | [BACKUP_RESTORE.md](BACKUP_RESTORE.md) | **TDB** API |
| External replication | [EXTERNAL_REPLICATION.md](EXTERNAL_REPLICATION.md) | **TDB** only |
| Архитектура / package map | [ARCHITECTURE.md](ARCHITECTURE.md) | **все продукты** |
| SDK Handle + pipeline | [SDK_SPEC.md](SDK_SPEC.md) | **все продукты** |
| ADR: SDK multi-product | [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md) | design |
| ADR: Central config (go-config) | [ADR_GO_CONFIG.md](ADR_GO_CONFIG.md) | accepted; delivery in multi-CR ADR |
| ADR: Instance Manager | [ADR_INSTANCE_MANAGER.md](ADR_INSTANCE_MANAGER.md) | storage/router pods (TDB) |
| ADR: CE / EE по слоям | [ADR_CE_EE_LAYERS.md](ADR_CE_EE_LAYERS.md) | delivery, observe, edition wiring |
| Release gate | [RELEASE_GATE.md](RELEASE_GATE.md) | `make release-gate` |

Charts reference: [../charts/README.md](../charts/README.md). Matrix e2e: [../test/matrix/README.md](../test/matrix/README.md).

---

## Типичные роли

**Хочу понять, почему не Ready** → [TROUBLESHOOTING.md](TROUBLESHOOTING.md) — TDB (`kubectl get tdb`).

**Хочу добавить продуктовый addon** → [SDK_SPEC.md](SDK_SPEC.md) + `operators/<product>/addons`.
