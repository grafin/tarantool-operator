# ADR: CE / EE — разделение по слоям

Status: **proposed**  
Date: 2026-08-28  
Depends on: [ADR_TDB_MULTI_CR_MIGRATION.md](ADR_TDB_MULTI_CR_MIGRATION.md), [ADR_GO_CONFIG.md](ADR_GO_CONFIG.md)

## Context

Multi-CR миграция вводит два edition Tarantool:

| Edition | Config delivery | Runtime observe |
|---------|-----------------|-----------------|
| **CE** | `file` (Secret → mount / `TT_CONFIG`) | static classifier from Pods |
| **EE** | `file` + `etcd` + `config.storage` | + go-discovery watch, drift, integrity publish |

`file` доступен **и в CE, и в EE**. EE — надмножество CE, не отдельный форк SDK.

Сегодня граница CE/EE размыта:

- `publish_storage.go` — switch по mode внутри `config`;
- `config/storage/file.go` лежит рядом с go-storage (L12);
- `ttcluster_controller.go` смешивает L4 orchestration с EE watch/drift (L7b/L8);
- `discover_job.go` и `discover_runtime.go` дублируют patch labels;
- `PlatformEnsurer` и `ReconcileAll` частично пересекаются → `ClusterEnsurer` + `ReconcileCluster`.

Цель ADR: **разделить CE и EE по пакетам без дублирования логики и без пересечения ответственности слоёв**.

## Decision

1. **CE/EE — не отдельные слои**, а **набор plug-in реализаций** на границах L7b (delivery), L8 (observe) и L2 (admission).
2. **Один Build, many Deliver, one Apply plan** — desired config строится только в L7a; transport и apply — через контракты.
3. **`edition/*` — только wiring** (регистрация реализаций), без бизнес-логики.
4. **CRD один** на оба edition; CE отсекает EE-режимы в L2 webhook.
5. **Зависимости только вниз**: L4 → L6 → {L5, L7, L8, L9, L10}.

## Модули OSS / EE (two-module plugin model)

```mermaid
flowchart TB
  subgraph OSS["tdb-operator (CE, public)"]
    CRD[L1 CRD types]
    WH_CE[L2 CE webhook]
    PL[L6 pipeline]
    GO[L7a goconf Build]
    DF[delivery/file]
    OS[observe/static]
    REG[edition.Registry API]
    CRD --> WH_CE --> PL
    PL --> GO --> DF
    PL --> OS
    REG -.-> PL
  end

  subgraph PRIV["tdb-operator-ee (private)"]
    DC[delivery/centralized]
    OD[observe/discovery]
    DR[drift]
    REG_EE[edition/ee/register]
    WH_EE[EE webhook overlay]
    MEE[cmd/manager-ee]
    REG_EE --> DC
    REG_EE --> OD
    REG_EE --> DR
    MEE --> REG_EE
    MEE --> WH_EE
  end

  REG_EE --> REG
  DC --> DF
  OD --> OS
```

CE binary (`cmd/manager --edition=ce`) линкует только OSS subgraph. EE plugin (`edition/ee`) регистрирует centralized delivery, drift watch и discovery observer поверх CE registry.

## Принципы (инварианты)

| # | Правило | Смысл |
|---|---------|-------|
| P1 | Один источник истины | Desired config — **только** L7a (`goconf` + collectors). |
| P2 | Build ≠ Deliver ≠ Apply | L7a → bytes + fingerprint; L7b → transport; L7c/L8/L9 → reload/restart. |
| P3 | Edition = wiring | `edition.CE` / `edition.EE` регистрируют impl, не содержат логики. |
| P4 | Зависимости вниз | L7b не импортирует L4; L8 не импортирует L9. |
| P5 | Интерфейс на границе | L6 знает `Publisher`, `TopologyObserver`, не go-storage. |
| P6 | file ∈ CE ∩ EE | `delivery/file` общий; EE **добавляет** `delivery/centralized`. |
| P7 | CRD один | Webhook CE deny `etcd`/`tarantool`, не отдельные CRD. |

## Карта слоёв и граница CE/EE

```text
L0  Helm / values          — edition в values (ce | ee), без логики
L1  CRD (Tt*, Tdb*)        — общие типы, ConfigDeliverySpec
L2  Webhook                — CE: deny etcd|tarantool; EE: полный enum + integrity
L3  operators/{tdb,tqe,tcs} — product → Handle (L5), без publish/discover
L4  operators/tt           — aggregate + вызов L6, без impl delivery
L5  adapt + cluster.Handle — граф CR → Handle
L6  pipeline               — шаги по контрактам Capabilities
L7  config
    L7a goconf             — CE+EE: Build, Validate, Marshal, Fingerprint
    L7b delivery           — CE+EE: file | EE: centralized (go-storage)
    L7c restart            — CE+EE: classify keys → делегат Apply
L8  runtime
    iproto                 — CE+EE: reload, box.info, vshard
    observe                — CE: static-from-pods | EE: + go-discovery watch
L9  workload               — CE+EE: Pod/PVC/SVC/Job
L10 backup/ops             — CE+EE
L11 instance-manager       — CE+EE: supervise + probes
L12 внешние backend'ы      — EE (etcd, config.storage); file = K8s API
L13 Tarantool data plane   — вне репо
```

| Компонент | CE | EE |
|-----------|----|----|
| L7a goconf | ✓ | ✓ |
| L7b `delivery/file` | ✓ | ✓ |
| L7b `delivery/centralized` | — | ✓ |
| L7c restart classifier | ✓ | ✓ |
| L8 iproto | ✓ | ✓ |
| L8 observe/static | ✓ | ✓ (fallback) |
| L8 observe/discovery | — | ✓ |
| L7 drift (via `delivery.Reader`) | — | ✓ |
| integrity Codec | — | ✓ (в centralized Publisher) |

## Целевая структура пакетов

```text
pkg/sdk/
  cluster/                    # L5
  pipeline/                   # L6
  config/
    goconf/                   # L7a
    collectors/               # L7a (вынести из корня config/)
    restart/                  # L7c
    delivery/
      api.go                  # Publisher, Reader, Watcher, Locker
      file/                   # CE+EE
      centralized/            # EE, //go:build ee
    drift/                    # EE: desired vs Reader.ReadAll()
  runtime/
    iproto/                   # L8 общий
    observe/
      api.go                  # TopologyObserver
      static/                 # CE
      discovery/              # EE, //go:build ee
  workload/                   # L9
  backup/, ops/               # L10
  edition/
    api.go                    # Registry, Capabilities, EEHooks
    register.go               # NewRegistry (CE static + optional EE hooks)
    ee/hooks.go               # EE centralized watch + drift

operators/tt/controller/      # L4: pipeline + edition.Registry
cmd/
  manager/                    # --edition=ce|ee
  manager-ce/                 # опционально
  manager-ee/                 # опционально
```

## Контракты между слоями

### L7a → L7b

```go
type Document struct {
    YAML        []byte
    Fingerprint string
    PerInstance map[string]EffectiveConfig // для L7c
}
```

L7b получает готовые bytes, не `*cluster.Handle` и не collectors.

### L7b delivery API

```go
type Publisher interface {
    Publish(ctx context.Context, doc Document) error
}
type Reader interface {
    ReadAll(ctx context.Context) ([]byte, error)
}
type Watcher interface {
    Watch(ctx context.Context, onChange func()) error
}
```

| Реализация | Publish | Read | Watch |
|------------|---------|------|-------|
| `file` | K8s Secret | — | — |
| `centralized` | go-storage Put | go-storage Get | etcd/storage watch |

**Запрет:** `drift` не обращается к etcd напрямую — только через `Reader`.

### L7c restart

```go
type ApplyPlan struct {
    ReloadInstances []string  // → L8 iproto
    RestartPods     []string  // → L9 recreate
    Skip            bool
}
```

| Delivery mode | Dynamic keys | Кто применяет |
|---------------|--------------|---------------|
| `file` | L7c → L8 `ReloadConfig` | оператор |
| `etcd` / `tarantool` | auto на инстансе | L7c не вызывает reload; static → L9 |

### L8 observe

```go
type TopologyObserver interface {
    Snapshot(ctx context.Context, h *cluster.Handle) (Snapshot, error)
    EnsureWatch(ctx context.Context, clusterID string, enqueue func()) error
}
```

| Edition | Impl | Поведение |
|---------|------|-----------|
| CE | `static.FromPods` | list Pods; `EnsureWatch` = no-op |
| EE | `discovery.Etcd` | go-discovery + watch → enqueue |

Общий patch labels — **один** `observe/apply.go`; job и runtime — два источника snapshot.

### L6 pipeline + Capabilities

```go
type Capabilities struct {
    Publisher delivery.Publisher
    Drift     drift.Checker      // nil в CE
    Observer  observe.TopologyObserver
    Restart   restart.Planner
}
```

Шаги pipeline:

```text
1. Handle уже aggregated (L5)
2. workloads per TtReplicaset (L9 Ensurer)
3. goconf.Build → Document (L7a)
4. Publisher.Publish (L7b)
5. Restart.Plan + Apply (L7c → L8/L9)
6. Observer.Snapshot (L8)
7. ops (L10)
```

**Удалить:** `switch mode` / `if TtCluster` из pipeline и `operators/tt` — только через `Capabilities`.

## Текущий техдолг → целевое место

| Сейчас | Проблема | Куда |
|--------|----------|------|
| `publish_storage.go` switch | transport в reconcile | `delivery/*` |
| `config/storage/file.go` | CE рядом с go-storage | `delivery/file` |
| `publish_reload.go` | L7c+L8 вместе | `restart/` + `iproto` |
| `drift.go` | дублирует read | `drift` → `delivery.Reader` |
| `ttcluster_controller` watch | L4 делает L7b/L8 | `edition.EE` hooks |
| `discover_job` + `discover_runtime` | дубль patch | `observe/apply.go` |
| `workload/export.go` | размывает L7/L9 | прямой import `config` |
| `PlatformEnsurer` vs `ReconcileAll` | ~~partial overlap~~ | `ClusterEnsurer` + `ReplicasetEnsurer` + `ReconcileCluster` |

## L2 — edition gate

```go
func AllowedDeliveryModes(ed Edition) []string
```

| Слой | CE | EE |
|------|----|----|
| Webhook | `configDelivery ∈ {file, ""}` | `file`, `etcd`, `tarantool` |
| Webhook | deny managed `configStorage` | allow |
| L7a Validate | общий JSON Schema | общий |

Webhook не дублирует goconf — только enum/deny.

## Бинари

**Фаза 1:** один `cmd/manager --edition=ce|ee`.

**Фаза 2:** `cmd/manager-ce` / `cmd/manager-ee`; CE без линковки `go-storage` / `go-discovery` (`//go:build ee`).

## План работ

### Фаза A — контракты (без смены поведения)

- [x] **N.A.1** `config/delivery/api.go` + `Document`
- [x] **N.A.2** `storage/file.go` → `delivery/file`
- [x] **N.A.3** go-storage → `delivery/centralized` (build-tag split в N.E.2)
- [x] **N.A.4** `runtime/observe/api.go`
- [x] **N.A.5** Gate: все тесты green

### Фаза B — убрать дубли discover/reload

- [x] **N.B.1** `observe/apply.go` — общий patch labels
- [x] **N.B.2** `observe/static` — CE TopologyObserver
- [x] **N.B.3** `restart/reload.go` — file-mode reload из `publish_reload.go`
- [x] **N.B.4** `edition/api.go` + `pipeline.Reconciler.Caps`

### Фаза C — вынести EE из L4

- [x] **N.C.1** `edition/ee/hooks.go`: Drift, StorageWatch
- [x] **N.C.2** `TtClusterReconciler` без прямых import discovery/drift (через `edition.Registry.EE`)
- [x] **N.C.3** CE registry: file + static only (`edition/ce/register`)

### N.G — Platform/product split (`operators/tt`)

- [x] **N.G.1** `ClusterWiring` / `ReplicasetWiring` в `operators/tt/controller`
- [x] **N.G.2** Product graph/addons/watches в `operators/{tdb,tqe,tcs}/controller/tt_*_wiring.go`
- [x] **N.G.3** `Load*Graph` в `operators/{tdb,tqe,tcs}/adapt/graph_load.go`
- [x] **N.G.4** `operators/tt` не импортирует `operators/{tdb,tqe,tcs}` (archlint)

### N.H — Pipeline на product CR (Phase 3)

- [x] **N.H.1** `ClusterPipelineRunner` в `operators/tt/controller`
- [x] **N.H.2** Pipeline + group watches на `TdbCluster` / `TqeCluster` / `TcsCluster`
- [x] **N.H.3** `TtClusterReconciler` — только aggregate status + fingerprint mirror

### Фаза D — L9 split ensure

- [x] **N.D.1** `ClusterEnsurer` vs `ReplicasetEnsurer`
- [x] **N.D.2** Удалить overlap `PlatformEnsurer` / `ReconcileAll` (`ReconcileCluster`)

### Фаза E — L2 + binary split

- [x] **N.E.1** Webhook CE/EE modes (`edition/admission.go`)
- [x] **N.E.2** `cmd/manager-ce` / `manager-ee` (edition locked; build-tag split — позже)
- [x] **N.E.3** Chart `edition: ce`
- [x] **N.E.4** Matrix CE/EE (`MATRIX_OPERATOR_EDITION`, helm `edition`)

### Фаза F — integrity (EE)

- [x] **N.F.1** `centralized.PublisherWithIntegrity` — единственное место Codec/Tx

## Матрица «кто что НЕ делает»

| Слой | Не делает |
|------|-----------|
| L3 product adapt | publish, discover, Pod create |
| L4 `operators/tt` | goconf build, go-storage, iproto |
| L6 pipeline | marshal YAML, etcd Put, label patch |
| L7a goconf | K8s writes, iproto, watch |
| L7b delivery | classify restart, aggregate CR |
| L7c restart | build config, Put to etcd |
| L8 iproto | publish config |
| L8 observe | publish, recreate pods |
| L9 workload | goconf collectors, drift compare |
| L10 ops | config delivery |
| edition/* | бизнес-логика |

## Release gate

- [ ] Один `goconf.Build` на reconcile; один fingerprint
- [ ] Нет `switch mode` в `operators/tt` и `pipeline`
- [ ] CE binary не импортирует `delivery/centralized`
- [ ] Drift только через `delivery.Reader`
- [ ] Discover: один `apply.go`, два observer
- [x] Webhook CE отклоняет `etcd`/`tarantool` (TdbCluster + TtCluster via `edition/admission`)
- [ ] E2E CE file + EE etcd (ADR E.9, K.5, K.6)

## Связанные документы

- [ADR_TDB_MULTI_CR_MIGRATION.md](ADR_TDB_MULTI_CR_MIGRATION.md) — § Доставка конфигурации, L7–L8, K.5/K.6

---

## Приложение A: CE / EE по официальной документации Tarantool

Источники (август 2026):

- [Overview — Community vs Enterprise](https://www.tarantool.io/en/doc/latest/overview/)
- [Compare editions](https://www.tarantool.io/en/compare/)
- [Centralized configuration storages](https://www.tarantool.io/en/doc/latest/platform/configuration/configuration_etcd/) — **EE only**
- [Configuration reference](https://www.tarantool.io/en/doc/latest/reference/configuration/configuration_reference/) — admonitions «Enterprise Edition only»
- [Supervised failover](https://www.tarantool.io/en/doc/latest/platform/replication/supervised_failover/) — **EE only**
- [tt cluster publish / integrity](https://www.tarantool.io/en/doc/latest/tooling/tt_cli/cluster/) — **EE only**
- [Tuple compression](https://www.tarantool.io/en/doc/latest/platform/ddl_dml/tuple_compression/) — **EE only**
- [Read views](https://www.tarantool.io/en/doc/latest/platform/ddl_dml/read_views/) — **EE only**
- [Security hardening (EE)](https://www.tarantool.io/en/doc/2.11/enterprise/security/)
- [Enterprise modules (rocks)](https://www.tarantool.io/en/doc/latest/platform/app/rocksref/)

### A.1 Общая модель

| | CE | EE |
|---|----|----|
| Лицензия | Open source | Commercial SDK + closed-source modules |
| Поддержка | Community, без SLA | Контракт, SLA, приоритетные патчи |
| Базовый runtime | in-memory + disk engine, Lua app server, replication, vshard | **всё из CE** + расширения |
| K8s operator | упоминается на [compare](https://www.tarantool.io/en/compare/) для EE | наш `tdb-operator` — платформа для обоих edition |

EE **не заменяет** CE: это надмножество. Многие возможности конфигурации (YAML config module, groups/replicasets, manual/election failover) доступны в CE.

### A.2 Config & cluster management (релевантно оператору)

| Возможность | CE | EE | Документация | Слой оператора |
|-------------|----|----|--------------|----------------|
| Локальный config file (`TT_CONFIG`, YAML) | ✓ | ✓ | [config module](https://www.tarantool.io/en/doc/latest/reference/reference_lua/config/) | L7b `delivery/file` |
| `config.reload: manual` + `config:reload()` | ✓ | ✓ (file mode) | configuration reference | L7c → L8 iproto |
| `config.reload: auto` (watch storage) | — | ✓ | centralized config docs | инстанс сам; L7b только Put |
| **`config.etcd.*`** | — | ✓ | configuration_etcd, config ref | L7b centralized |
| **`config.storage.*`** | — | ✓ | configuration_etcd, config ref | L7b centralized |
| Роль **`config.storage`** на replicaset | — | ✓ | configuration_etcd | L9 managed CS pods |
| `tt cluster publish` → etcd / TCS | — | ✓ (EE tt) | tt_cli/cluster | L7b (go-storage) |
| **`--with-integrity-check`** publish | — | ✓ | tt_cli/cluster | L7b EE (integrity Codec) |
| **`--integrity-check`** start/show | — | ✓ | tt_cli/cluster, Tarantool DB examples | runtime EE; оператор может передать flags |
| Supervised failover (`replication.failover: supervised`) | — | ✓ | supervised_failover | L7a knob + **отдельный** failover coordinator (не обязательно operator) |
| Tarantool Cluster Manager (TCM) | — | ✓ | tcm docs | вне operator; UI для EE кластеров |

**Важно из docs:** centralized storage (`config.etcd`, `config.storage`) явно помечено *«supported by the Enterprise Edition only»*. Локальный файл — **общий** путь; EE не отменяет file mode.

Пути ключей (единые для EE):

- `<prefix>/config/*`, полный документ: `<prefix>/config/all`
- env: `TT_CONFIG_ETCD_*`, `TT_CONFIG_STORAGE_*`

### A.3 Security & compliance (runtime EE; оператор частично)

| Возможность | CE | EE | Оператор |
|-------------|----|----|----------|
| Password auth, базовые users/roles | ✓ | ✓ | L9 credentials Secret, collectors |
| **`audit_log.*`** | — | ✓ | validate deny в CE; проброс в config YAML (EE) |
| **`iproto.*.params.transport: ssl`** (TLS iProto) | — | ✓ | L9 TLS mounts, collectors |
| RBAC / security enforcement | частично | ✓ расширенно | product config |
| LDAP / OpenLDAP (`ldap` rock) | — | ✓ | product / app layer |
| FSTEC / compliance packaging | — | ✓ | вне scope operator |

### A.4 Replication & failover

| Режим | CE | EE | Оператор |
|-------|----|----|----------|
| `manual` failover | ✓ | ✓ | L7a topology collector |
| `election` failover | ✓ | ✓ | L7a; без coordinator |
| **`supervised`** failover | — | ✓ | webhook deny в CE; EE — config knob + optional coordinator Deployment |
| `failover.log.*` | — | ✓ | EE config only |
| etcd для state коordinator | — | ✓ (типично) | L9 etcd + L7b если managed |

Supervised failover **не требует** centralized config, но docs рекомендуют etcd для HA коordinators.

### A.5 Data plane & DDL (runtime; оператор не реализует)

| Возможность | CE | EE | Оператор |
|-------------|----|----|----------|
| Declarative schema (DDL module, YAML) | ✓ | ✓ | через `NativeConfig` / app |
| **Non-blocking DDL** | — | ✓ | не orchestrate |
| **Tuple compression** | — | ✓ | allow in config; validate image tag EE |
| **Read views** | — | ✓ | app concern |
| **`flightrec.*`** | — | ✓ | config knob EE |
| **`wal.ext.*`**, `wal.retention_period` (3.1+) | — | ✓ | config knob EE |

### A.6 Connectors & enterprise modules (EE SDK)

Closed-source / EE rocks ([rocksref](https://www.tarantool.io/en/doc/latest/platform/app/rocksref/)):

- `ldap`, `odbc`, `oracle`, `task` (background tasks)
- расширенный мониторинг, tracing

Оператор **не** ставит эти модули — только совместимый EE image в `podTemplate`.

### A.7 Сводка: что должно попасть в `edition.CE` vs `edition.EE`

**`edition.CE` (operator capabilities):**

- L7b: `delivery/file` only
- L7c: manual reload + static-key rolling restart
- L8: `observe/static`, iproto
- L2: deny `configDelivery: etcd|tarantool`, deny supervised failover, deny EE-only config sections
- L9/L10: полный workload/backup pipeline на file config

**`edition.EE` (добавляет к CE):**

- L7b: `delivery/centralized` (etcd + config.storage), integrity publish
- L7: drift watch via `delivery.Reader`/`Watcher`
- L8: go-discovery watch → enqueue
- L2: allow EE delivery modes + integrity annotation
- L7a validate: allow `config.etcd`, `config.storage`, `audit_log`, `flightrec`, `wal.ext`, ssl iproto — **без отдельного builder**

**Вне `edition.*` (не пакеты оператора):**

- TCM, LDAP, ODBC, Oracle connectors
- tuple compression, read views, non-blocking DDL (runtime EE)
- vendor support, DBaaS

### A.8 Расхождения с текущим ADR оператора (нужно учесть)

| Тема | Документация Tarantool | Наш ADR / код |
|------|------------------------|---------------|
| file mode | CE **и** EE | ✓ совпадает |
| centralized config | EE only | ✓ совпадает |
| integrity | EE only (`tt cluster publish`) | `PublisherWithIntegrity` + CR `configStorage.integrity` |
| supervised failover | EE only | есть в collectors; **нет** отдельного coordinator Deployment |
| TLS iProto | EE only | оператор монтирует TLS для всех продуктов — **проверить** EE image gate |
| discover | EE tt / go-discovery для centralized | CE: static pods — ✓ по плану |
| TCM | EE UI | не интегрируем в operator |

### A.9 Рекомендации для webhook / validate (из docs)

CE admission должен отклонять (non-exhaustive):

- `spec.configDelivery.type ∈ {etcd, tarantool}`
- `spec.configStorage` (managed/external)
- `replication.failover: supervised` в NativeConfig
- top-level keys: `audit_log`, `flightrec`, `wal.ext`, `failover.log` (если появятся в CR)
- `iproto.*.params.transport: ssl` — **опционально** (TLS полезен и в CE deployments; product decision)

EE admission: разрешить выше + optional `integrity` / publish signing keys via Secret reference.

