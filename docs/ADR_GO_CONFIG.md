# ADR: Central config на go-config

Status: **accepted** (go-config builder shipped)  
Supersedes: ad-hoc `ConfigDoc` / overlay render — **multi-CR delivery** in [ADR_TDB_MULTI_CR_MIGRATION.md](ADR_TDB_MULTI_CR_MIGRATION.md) + [ADR_CE_EE_LAYERS.md](ADR_CE_EE_LAYERS.md) (`pkg/sdk/config/delivery/*`).  
Date: 2026-08-28  
Implemented: 2026-08-28  
Depends on: [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md)

## Context

Сегодня `config.yml` собирается через **go-config** (`pkg/sdk/config/goconf`):

- `BuildDocumentMap` — operator-owned document (topology, hooks, augmenter);
- collectors: product defaults (`ProductConfigDefaults`), tier-2 `Hierarchy`, tier-3 `document`;
- `RenderConfigYAML` → `MarshalGoconfYAML` + embedded Tarantool JSON Schema;
- pre-publish `ValidateConfigYAML` перед `tt cluster publish`;
- legacy `ConfigDoc` / `deepMergeOverlay` удалены.
- product defaults в chart `config.groups` / `ProductConfigDefaults` (hooks только для TQE/TCS warehouse users);
- topology (`groups.*.replicasets/instances`) — в `spec.config` (tier 2); оператор дополняет `iproto` и считает shard×RF для workload;
- publish в etcd — Job `tt cluster publish`;
- валидации по JSON Schema tt почти нет → ошибки в pod (CrashLoop).

[Tarantool go-config](https://github.com/tarantool/go-config) (`github.com/tarantool/go-config/v2`) — целевой движок central config: иерархия `global → groups → replicasets → instances`, merge-стратегии, `Effective()`, collectors (map/file/env/etcd), schema validation, `MarshalYAML`.

Цель: **полностью заменить** render/overlay на go-config, сохранив reconcile, Jobs, fingerprint-gates и product hooks.

## Decision

1. **Единственный builder** central config — go-config (`pkg/sdk/config/goconf`).
2. **Публичный контракт** для пользователя — три уровня (см. ниже), не «всё в values».
3. **Publish-транспорт** в v1 без изменений: ConfigMap + `tt cluster publish` Job; pre-publish — `cfg.Validate()`.
4. **Оператор владеет** topology, instance names, `iproto.listen`/`advertise`, credentials placeholders — не отдаём в values/overlay.

## Публичный контракт (API)

### Tier 1 — Curated (typed)

Безопасные поля в Helm values / CR (failover, TLS, credentials, product knobs):

| Область | Примеры | Все 4 продукта |
|---------|---------|----------------|
| Replication | `config.global.replication.failover`, bootstrapStrategy, manualLeaders | да |
| Topology | `config.groups.*.replicasets/instances` | да |
| Roles / app | `config.groups.*.roles`, `config.groups.*.app.module` | все продукты (roles в chart; hooks — только `roles_cfg`) |
| Product | queues (TQE), aggregatorSchema (TCS) | per product |
| Credentials | `credentialsSecret`, `credentials.users` (+ Secret refs) | да |

Tarantool global knobs (`log`, `memtx`, `wal`, `sharding`, …) — **только** `config.global` (defaults в chart + `DefaultGlobalKnobs` collector).

**Удалено:** `spec.app`, `topology.*`, `storage.replicasetCount`, Helm `extraUsers`, backup modes `hotMemtx`/`replicaCold`/`walContinuous`.

### Tier 2 — Hierarchical overlay

Иерархический overlay по уровням tt (`config.global` — основной UX для app knobs):

```yaml
spec:
  config:
    global:
      replication: { failover: election }
    groups:
      storages:
        memtx: { memory: 536870912 }
    replicasets: {}      # опционально
    instances: {}        # опционально, редко
```

Helm values зеркалируют те же ключи. go-config: отдельные collectors + `WithInheritance(Global, groups, replicasets, instances)`.

**Расширение относительно сегодня:** overlay на всех продуктах (не только TDB), group/replicaset/instance overrides, корректный merge (append/deep/replace).

### Tier 3 — Expert (opt-in)

`spec.config.document` — фрагмент полного config.yml. Только с schema validation; в доке — «на свой риск», несовместимость с auto-topology не гарантируется.

### Запрещено в overlay (всегда)

- пароли / secrets (только `config.context` + Secret);
- `credentials` / `config.context` в overlay (operator-owned collectors);
- `iproto.listen` / `advertise.client` (DNS headless);
- произвольный `leader` без `manualLeaders` API.

Пользователь **объявляет** `groups.*.replicasets.*.instances` в tier-2; оператор мержит skeleton + iproto.

## Архитектура после миграции

```text
CR + Helm values
    → adapt → cluster.Handle
    → goconf.Build(h) :
        collectors: [product defaults, platform, topology/instances, tier1, tier2, tier3]
        WithInheritance(...)
        WithJSONSchema(tt schema)
        Build() → Validate()
    → MarshalYAML() → ConfigMap
    → ReconcileConfigPublish → tt Job → etcd
    → (опц.) etcd collector → diff в status
```

Удаляется: `ConfigDoc`, `deepMergeOverlay`, большая часть `render.go`.

Остаётся: `publish.go`, `bootstrap.go`, `fingerprint.go` (адаптировать), `restart.go`, `secret.go`.

## Фазы

### Фаза 0 — Подготовка (1–2 дня)

| # | Задача | Критерий |
|---|--------|----------|
| 0.1 | Pin `go-config/v2` в go.mod | `go test ./...` |
| 0.2 | Источник JSON Schema tt (embed / artifact / версия с tt) | путь в `goconf` |
| 0.3 | ADR approved, ссылка в SDK_SPEC | этот документ |
| 0.4 | Согласовать CR shape `spec.config` (tier 2) для 4 Kind | draft в api types |

### Фаза 1 — PoC + адаптер (3–5 дней)

| # | Задача | Критерий |
|---|--------|----------|
| 1.1 | Пакет `pkg/sdk/config/goconf` (builder facade) | unit tests |
| 1.2 | Collectors: defaults, topology instances, tier1 knobs | — |
| 1.3 | Golden test: TNT 1×1 `Effective(instance)` == текущий `RenderConfigYAML` | parity |
| 1.4 | `cfg.Validate()` на golden | 0 errors |
| 1.5 | **Не** переключать production path | render.go жив |

### Фаза 2 — Продукты (2–3 недели)

Порядок: **TNT → TDB → TQE → TCS** (нарастающая сложность).

| # | Задача | Критерий |
|---|--------|----------|
| 2.1 | Перенести hooks `RolesCfg`, augmenter (ext repl), TQE queues, TCS aggregator | golden per product |
| 2.2 | Tier 2 overlay в CR + helm templates (все 4 charts) | helm template smoke |
| 2.3 | Webhook: deny secrets in overlay, deny instance topology keys | validate tests | **done** |
| 2.4 | Переключить `RenderConfigYAML` → thin wrapper над `goconf` | `make test` | **done** |
| 2.5 | Matrix `Test_1x1` зелёный per product | e2e-matrix | manual / CI |

### Фаза 3 — Pipeline и observe (1 неделя)

| # | Задача | Критерий |
|---|--------|----------|
| 3.1 | Pre-publish: `Validate()` → `SetFailed(InvalidConfig, keypath)` | unit + matrix | **done** |
| 3.2 | `ConfigPublishFingerprint` от canonical YAML или stable hash | нет лишних publish | **done** |
| 3.3 | (опц.) etcd storage collector: desire vs fact в status message | manual на stand | deferred |
| 3.4 | Обновить USE_CASES §2, COOKBOOK, TROUBLESHOOTING | docs | **done** |

### Фаза 4 — Cleanup (2–3 дня)

| # | Задача | Критерий |
|---|--------|----------|
| 4.1 | Удалить `ConfigDoc`, `overlay.go`, legacy render | нет импортов | **done** (overlay.go = tier-2 parse/deny) |
| 4.2 | Удалить `spec.tarantool.configOverlay` (только `spec.*.config`) | CRD без поля | **done** |
| 4.3 | `make check` + full matrix | CI green | manual / CI |

## Тестирование

| Уровень | Что |
|---------|-----|
| Unit | golden YAML per product/topology; `Effective()` per instance; Validate errors |
| Parity | таблица из `render_test.go`, `adapt_test.go` (TDB peer-in-shard, side group) |
| Integration | после publish: etcd → `Effective()` совпадает с desire |
| Matrix | `Test_1x1`, `Test_FullLifecycle`, TLS, TQE gRPC, TCS без scheduler |
| Stand | `stand-test-all.sh`; TQE fsGroup + config validate до CrashLoop |

## Риски и митигация

| Риск | Митигация |
|------|-----------|
| go-config молодая lib | pin version; mirror; upstream issues |
| Merge semantics ≠ tt | golden + `tt cluster show` на stand |
| Fingerprint drift → лишние publish | canonical marshal / explicit digest API |
| Сломать TDB ext repl / augmenter | отдельные golden + matrix Test_ExtRepl |
| TCS schema / aggregator_role | product schema validator + правильный образ в CI |
| Scope creep «всё в values» | tier model в ADR + webhook guards |

## Non-goals (v1)

- Hot-reload через `MutableConfig` в runtime (оператор = desired state).
- Прямая запись в etcd без `tt cluster publish` (фаза post-v1).
- Замена K8s workload reconcile.
- Vault / NetworkPolicy / Ingress.

## Первый PR (рекомендация)

**Только фаза 0 + 1:** `go.mod`, `pkg/sdk/config/goconf`, golden TNT 1×1, без переключения production. Review parity diff → merge → фаза 2 TNT+TDB.

## Consequences

- Единый config layer для 4 продуктов; TQE/TCS перестают жить только на Go defaults.
- Пользователь получает **значительно более широкий** config через tier 2, не ломая оператор.
- «Полный» config.yml — через tier 2–3 + schema, не через бесконечный список values keys.
- Команда tt/go-config — естественный партнёр по schema и inheritance bugs.

## См. также

- [USE_CASES.md §2](USE_CASES.md) — config publish
- [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md) — multi-product SDK
