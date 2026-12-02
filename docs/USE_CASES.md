# Use cases: что делает оператор и какие проблемы закрывает

Документ для продукта / on-call / ревью capabilities. Технические детали — в [OPERATOR.md](OPERATOR.md), [BACKUP_RESTORE.md](BACKUP_RESTORE.md), [TROUBLESHOOTING.md](TROUBLESHOOTING.md).

> **Охват:** §1–16 — **TarantoolDB**; §17–19 — plain Tarantool, TQE, TCS. Установка всех продуктов — [COOKBOOK.md](COOKBOOK.md). Навигация — [README.md](README.md).

Оператор приводит **желаемое состояние** `TdbCluster` CR к фактическому в Kubernetes: создаёт и чинит кластер, а не только «ставит Helm chart».

### Как читать values

Фрагменты ниже — **helm values** (chart рендерит CR Spec). Установка:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/<chart> \
  -n <ns> --create-namespace -f my-values.yaml
# или: отредактировать config.groups в values
```

Полный reference: `charts/<chart>/values.yaml`. Готовые overlays: `charts/<chart>/examples/`.

| Продукт | Cluster chart | Operator chart |
|---------|---------------|----------------|
| TarantoolDB | `tarantooldb` | `tdb-operator` |
| Plain Tarantool | `tarantool-sample` | `tdb-operator` |
| TQE | `tarantool-queue` | `tqe-operator` |
| TCS | `tarantool-columnstore` | `tcs-operator` |

---

## Карта: проблема → use case

| Боль клиента / платформы | Use case | Как решает оператор |
|--------------------------|----------|---------------------|
| Ручная сборка router/storage/etcd/TCM | [1. Создание кластера](#1-создание-кластера) | Pods + PVC + Services + credentials из Spec |
| Конфиг руками / рассинхрон инстансов | [2. Конфигурация](#2-конфигурация-и-publish) | `config.yml` → etcd via `tt cluster publish` |
| Кластер поднялся, vshard не bootstrap | [3. Bootstrap](#3-bootstrap-vshard) | Job после Ready pods |
| Смена topology ломает buckets | [4. Scale / rebalance](#4-масштабирование-и-rebalance) | Forbid по умолчанию; Force + rebalance Job |
| Rolling image upgrade убивает primary | [5. Upgrade](#5-rolling-upgrade) | replicas first; optional switchover wait |
| Нет бэкапов / restore скриптами | [6. Backup / restore](#6-backup--restore) | CronJob + one-shot Job, fingerprint |
| Неверный Spec доходит до прода | [7. Admission](#7-admission-webhooks) | validating + mutating webhooks |
| Секреты в Spec / etcd audit | [8. Credentials](#8-credentials) | только `passwordSecretRef` |
| Непонятно что сломалось | [9. Status / failure](#9-status-и-понятность-поломки) | Phase, Ready, `status.failure` + fix |
| Spaces / внешняя репликация | [10–11](#10-spaces) | частичная поддержка (см. ниже) |
| Аварийные работы | [12. Break-glass](#12-break-glass-и-pause) | pause reconcile |

---

## 1. Создание кластера

**Проблема:** без оператора нужно вручную собрать topology, volumes, DNS, users, порядок старта.

**Use case:** описать CR (routers / storage shards×RF / etcd / TCM / image / placement) → получить рабочий кластер.

**Как:**
1. Валидация Spec (webhook + reconcile).
2. Owned credentials Secret из `passwordSecretRef`.
3. etcd pods → ConfigMap `config.yml` (placeholders only) + Secret `{instance}-tcm-config` → router/storage/TCM pods + PVC + headless Services + PDB.
4. Ready = role-based: storage + router + etcd (+ TCM) Ready.

**Не делает:** GitOps сам по себе — только reconcile того, что уже в API.

**Values**

`charts/tarantooldb`:

```yaml
name: demo
config:
  global:
    replication:
      failover: election
  groups:
    routers:
      roles:
        - roles.crud-router
        - roles.metrics-export
      app:
        module: app.vshard_bootstrapper
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
    storages:
      roles:
        - roles.crud-storage
        - roles.metrics-export
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
        replicaset-storage-1:
          instances:
            demo-storage-1-0: {}
            demo-storage-1-1: {}
storage:
  persistence:
    storageClassName: standard
    dataSize: 10Gi
etcd:
  replicaCount: 3
  persistence:
    size: 2Gi
tcm:
  enabled: true
  replicaCount: 1
```

`charts/tarantool-sample` — то же + plain roles в `config.groups`:

```yaml
config:
  groups:
    routers:
      roles: []
      app:
        module: ""
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
    storages:
      roles: []
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
```

`charts/tarantool-queue`:

```yaml
name: demo
config:
  groups:
    routers:
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
queues:
  - name: default
```

`charts/tarantool-columnstore` (без router):

```yaml
name: demo
config:
  groups:
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
        replicaset-storage-1:
          instances:
            demo-storage-1-0: {}
            demo-storage-1-1: {}
scheduler:
  enabled: true
  replicas: 1
  port: 9999
```

---

## 2. Конфигурация и publish

**Проблема:** правки `box.cfg` / roles / TLS на каждом инстансе → дрейф.

**Use case:** изменить knobs в Spec (`config.global`, tier-2 overlay) → единый config в etcd.

**Как:**
1. `goconf.Build` из Spec (operator topology + `config.global` / groups / document).
2. **Pre-publish:** `ValidateConfigYAML` (Tarantool JSON Schema) — при ошибке `InvalidConfig` в status с keypath, publish **не** стартует.
3. ConfigMap → Job `tt cluster publish`.
4. Fingerprint = stable hash canonical `config.yml` (`goconf:…`); republish при любом изменении assembled config.
5. После publish: rolling restart router/storage при **уменьшении memtx** или смене **wal_mode** (не dynamic / cannot decrease). Увеличение memtx — только annotation, без рестарта.

**Admission (до записи CR):** validating webhook отклоняет `password`/`secret`/`token` в `spec.config.*` и operator-owned keys (`groups.*.replicasets`, `iproto.listen`).

**Проблемы, которые ловит:** `InvalidConfig` → schema/keypath в Message; `ConfigPublishFailed` → Job logs + etcd Ready ([TROUBLESHOOTING](TROUBLESHOOTING.md)).

**Values**

`charts/tarantooldb` / `tarantool-sample`:

```yaml
config:
  global:
    log:
      level: info
    memtx:
      memory: 536870912    # 512Mi
    wal:
      mode: write
    snapshot:
      by:
        interval: 3600
tls:
  enabled: true
  existingSecret: demo-tls       # или пусто → operator создаст
```

`charts/tarantool-queue` / `tarantool-columnstore`:

```yaml
tls:
  enabled: true
  existingSecret: demo-tls
# TCS: command: ""  # override entrypoint образа при необходимости
```

---

## 3. Bootstrap vshard

**Проблема:** pods живы, но sharding/bootstrap не выполнен.

**Use case:** после первого publish автоматически поднять vshard.

**Как:** Job bootstrap (после Ready router/storage). Failure → `BootstrapFailed`.

**Values:** отдельного knob нет — срабатывает после publish при topology с vshard.

| Продукт | Примечание |
|---------|------------|
| TDB / TNT / TQE | `config.groups.storages` с ≥1 replicaset + router group → bootstrap Job |
| TCS | vshard bootstrap **нет** (storage-only) |

```yaml
# TDB / TNT / TQE — минимум для bootstrap
config:
  groups:
    routers:
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
```

---

## 4. Масштабирование и rebalance

**Проблема:** уменьшить shards/replicas → потеря данных; увеличить → buckets не перераспределены.

**Use case:**
- **Scale-up** storage/router → новые pods + republish + rebalance.
- **Scale-down** storage → по умолчанию **Forbid** (лишние pods остаются, `scaleDownBlocked`).
- Явный **Force** / annotation `allow-scale-down=true` → delete surplus + rebalance Job.

**Как решает риск потери данных:** безопасный default Forbid; Force — осознанный data risk с документированным CTA.

**Values**

Scale-up (все с router+storage):

```yaml
config:
  groups:
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
        replicaset-storage-1:
          instances:
            demo-storage-1-0: {}
            demo-storage-1-1: {}
    routers:
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
```

Scale-down Force:

```yaml
scaleDownPolicy: Force
# или annotation на CR (TDB): tarantool.example.org/allow-scale-down=true
```

| Продукт | Chart keys |
|---------|------------|
| TDB / TNT | `storage.*` / `router.*`, `scaleDownPolicy` |
| TQE | то же |
| TCS | `topology.shards/replicas`; rebalance Job **нет** |

---

## 5. Rolling upgrade

**Проблема:** одновременный рестарт primary → downtime / split.

**Use case:** смена image tag → поочерёдное обновление pods.

**Как:**
- Сначала replicas, designated primary (index 0 / label) последним; one-by-one; quorum в shard при RF>1.
- Перед удалением primary (RF>1): Ready peer + `upstream.status == follow` (если доступны credentials для iproto).
- `primaryUpdateMethod=restart` — demote best-effort; gates выше всё равно для primary.
- `switchover` — demote обязателен; те же gates для primary.

**Values**

```yaml
image:
  repository: registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb
  tag: "3.2.1"
primaryUpdateMethod: switchover   # TDB/TNT: restart|switchover
```

| Продукт | Keys | Значения |
|---------|------|----------|
| TDB / TNT | `primaryUpdateMethod` | `restart` \| `switchover` |
| TQE / TCS | `primaryUpdateMethod` | `recreate` (chart default) |

---

## 6. Backup / restore

**Проблема:** нет расписания бэкапов; restore руками с PVC.

**Use case:**
- `spec.backup.boxBackup` → CronJob `{instance}-backup-box` (full / `box.backup`, CSI-safe orchestrator + member Jobs; S3 `destination` / `s3SecretRef`).
- `spec.restore` → per-member Jobs (`kind` + optional `includeWal`); **блокирует** pipeline пока не Succeeded + fingerprint annotation.

**Как чинит сбои:** Failed restore **не** auto-retry → annotate `restore-retry=<fingerprint>` ([BACKUP_RESTORE.md](BACKUP_RESTORE.md)).

Ops Jobs наследуют **storage** placement. Рецепты helm: [COOKBOOK.md](COOKBOOK.md), [BACKUP_RESTORE.md](BACKUP_RESTORE.md).

**Values**

`charts/tarantooldb` (full-only `boxBackup`):

```yaml
backup:
  destination: s3://my-bucket/demo
  s3SecretName: demo-tdb-s3        # Secret вне Helm
  boxBackup:
    enabled: true
    schedule: "0 22 * * *"
    retentionCount: 7
restore:
  enabled: true
  kind: box
  includeWal: true
```

`charts/tarantool-queue` / `tarantool-columnstore` (упрощённый backup в chart):

```yaml
backup:
  enabled: true
  schedule: "0 2 * * *"
  destination: s3://my-bucket/tqe-demo
  s3SecretRef: demo-tdb-s3
  retention: 7
restore:
  enabled: true
  destination: s3://my-bucket/tqe-demo
  s3SecretRef: demo-tdb-s3
```

Overlay: `charts/tarantooldb/examples/backup-box-only.yaml`.

---

## 7. Admission webhooks

**Проблема:** некорректная topology / RF / etcd even / plaintext password попадает в кластер.

**Use case:** отклонить или дополнить CR на create/update.

**Как:** validating (constraints, `passwordSecretRef`) + mutating (defaults). `failurePolicy: Fail`.

**Values** — operator chart (не cluster):

```yaml
# charts/tdb-operator | tqe-operator | tcs-operator
webhook:
  enabled: true
  certManager: false          # true + Issuer в кластере
  # url: https://127.0.0.1:9443   # minikube hostNetwork
hostNetwork: false
```

---

## 8. Credentials

**Проблема:** пароль в Spec → утечка в etcd/audit; Jobs без единого Secret.

**Use case:** platform Secret → owned `{instance}-tdb-credentials` для TT Jobs / router.

**Как:** Spec только `passwordSecretRef`; plaintext отвергается. В Helm chart — не класть пароль/S3 keys в values (только имя Secret).

**Values** (все cluster charts):

```yaml
clientUser: client
clientPasswordSecret:
  create: true              # chart создаёт {name}-client-password
  key: password
# create: false + name: my-precreated-secret
```

TQE gRPC users — pre-create Secrets; warehouse users остаются в product hooks (TQE producer/consumer).

---

## 9. Status и понятность поломки

**Проблема:** «кластер красный», on-call не знает куда смотреть.

**Use case:** за 60 секунд понять reason и next step.

**Как:**
- `status.phase`, Ready/Progressing/Degraded conditions.
- `status.failure.{reason,message,fix,objectKind,objectName}`.
- Printcolumn Reason; Events с тем же `fix:`.
- Auto-clear Failure при Healthy (кроме осознанных gate’ов вроде Restore Failed).

Матрица reason → fix: [TROUBLESHOOTING.md](TROUBLESHOOTING.md).

**Values:** read-only — смотреть `status` после install. Для отладки шагов:

```yaml
# TDB: annotation не нужна; смотреть status.lastOperation, status.failure
labels:
  team: debug
```

---

## 10. Spaces

**Проблема:** создать spaces декларативно.

**Use case:** `spec.spaces[]` → Job `box.schema.space.create` (name/engine).

**Ограничение:** indexes / format / grants **не** применяются (API-reserved). Failure → `SpacesFailed`.

**Values** (только TDB / TNT):

```yaml
spaces:
  - name: orders
    engine: memtx
  - name: archive
    engine: vinyl
```

TQE/TCS: — (нет spaces Job).

---

## 11. External replication

**Проблема:** заявить hybrid/DR endpoints в CR.

**Use case:** `spec.externalReplication` → `status.externalReplicationReady` при non-empty endpoints.

**Ограничение:** оператор **не** поднимает туннели/Vault и не пишет replication в config автоматически — дальше TCM / ручной Job ([EXTERNAL_REPLICATION.md](EXTERNAL_REPLICATION.md)).

**Values** (только TDB / TNT):

```yaml
externalReplication:
  enabled: true
  mode: async
  strategy: declareOnly
  endpoints:
    - client@remote-host:3301
```

TQE/TCS: —.

---

## 12. Break-glass и pause

**Проблема:** оператор мешает ручному recovery.

**Use case:** остановить мутации.

**Как:** annotation `reconciliationLoop=disabled` → Phase `ReconcilePaused`, reconcile без изменений. Снять annotation → продолжить.

**Values**

```yaml
# TDB / TNT
annotations:
  tarantool.example.org/reconciliationLoop: disabled

# TQE — domain queue.dataplatform.vk.team (см. CRD)
# TCS — domain columnstore.dataplatform.vk.team
```

---

## 13. PVC lifecycle

| Проблема | Решение |
|----------|---------|
| Удалили CR — пропали данные | `pvcRetention=retain` (default): strip ownerRefs |
| Нужен полный cleanup | `pvcRetention=delete` |
| Lost / битый том | annotate unusable; **не** recreate вслепую; `UnusablePVC` блокирует Ready |

**Values** (все cluster charts):

```yaml
pvcRetention: retain    # retain | delete
```

---

## 14. Scheduling / placement

**Проблема:** Jobs бэкапа на нодах без PVC; разные NG для router/storage.

**Use case:** per-role `nodeSelector` / tolerations / affinity на router, storage, tcm, etcd; ops Jobs → storage placement. Для etcd — `podSecurityContext` из Spec (chart defaults под uid образа).

**Values**

TDB / TNT:

```yaml
placement:
  nodeSelector:
    disk: ssd
storage:
  nodeSelector:
    node-role: tdb-storage
  tolerations:
    - key: dedicated
      operator: Equal
      value: tdb
      effect: NoSchedule
router:
  nodeSelector:
    node-role: tdb-router
```

TQE: per-role `placement` в chart пока нет — ops Jobs наследуют storage placement из operator; используйте `topology` + `persistence.storage.storageClassName`.

TCS:

```yaml
persistence:
  storage:
    storageClassName: fast-ssd
# scheduler наследует product placement из operator reconcile
```

---

## 15. Observability (baseline)

**Проблема:** нет сигнала о здоровье reconcile.

**Use case:** metrics на HTTPS `:8443` с authn/authz (phase, reconcile/rebalance counters); Ready conditions для алертов. Метрики самого Tarantool — через `roles.metrics-export` / ServiceMonitor в chart (не этот репозиторий целиком).

**Values** — operator charts:

```yaml
# charts/tdb-operator
metrics:
  secure: true
  bindAddress: ":8443"
  service:
    enabled: true
    port: 8443

# charts/tqe-operator | tcs-operator
metrics:
  secure: false
  bindAddress: ":8080"
```

TDB cluster — metrics endpoint для scrape:

```yaml
managedServices:
  metrics:
    enabled: true
    type: ClusterIP
```

---

## 16. Plain Tarantool (`tarantool-sample`)

**Проблема:** нужен cntdb-платформенный кластер без ролей TarantoolDB (CRUD/dictionary/vshard bootstrapper).

**Use case:** тот же `TdbCluster` Kind и `tdb-operator`, chart с пустыми application roles и etcd prefix `/tnt`.

| | TDB | Plain Tarantool |
|--|-----|-----------------|
| Chart | `tarantooldb` | `tarantool-sample` |
| Roles в config | `roles.crud-*`, dictionary, `app.vshard_bootstrapper` | `config.groups.*.roles: []`, `app.module: ""` |
| etcd prefix | product default | `/tnt` (`ttConfigEtcdPrefix`) |
| App image | тот же `tarantooldb` image | тот же |

**Как:** общий SDK pipeline (workloads → publish → bootstrap → upgrade → backup). Product addons TDB (spaces, extrepl) не применяются — в chart они выключены.

**Не делает:** отдельный manager; это не «другой оператор», а другой Helm defaults поверх того же CR Kind.

**Values** (минимальный plain-кластер):

```yaml
# charts/tarantool-sample — полный пример для §1–6, 8, 13–16
name: demo
config:
  groups:
    routers:
      roles: []
      app:
        module: ""
    storages:
      roles: []
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
clientPasswordSecret:
  create: true
scaleDownPolicy: Forbid
primaryUpdateMethod: restart
pvcRetention: retain
```

Operator: тот же `tdb-operator` + `rbac.secretNamespaces[0]=tnt-demo`.

---

## 17. Queue Enterprise (TQE)

**Проблема:** вручную собирать очереди на Tarantool + опционально gRPC ingress/egress для клиентов.

**Use case:** `TqeCluster` CR → storage/router/etcd + очереди в config + optional gRPC Producer/Consumer.

| Возможность | Как |
|-------------|-----|
| Платформа (pods, publish, bootstrap, upgrade, rebalance) | SDK `pkg/sdk/pipeline` |
| Очереди | `spec.queues[]` → `roles.tqe-storage.queues` в config (hooks) |
| gRPC Producer/Consumer | `spec.grpc` → STS addon (`operators/tqe/addons`); overlay `charts/tarantool-queue/examples/grpc.yaml` |
| Credentials producer/consumer | product hooks + `grpcUserSecrets` в chart |
| Backup / restore | тот же SDK full-only backup (`spec.backup` / `spec.restore`) |
| Manager | отдельный binary `tqe-manager`, chart `tqe-operator` |

**Отличия от TDB:** свой CRD/API group (`queue.dataplatform.vk.team`), нет TCM/spaces/extrepl; rebalance vshard есть (router+storage topology).

**Не делает:** pub/sub как отдельный chart-компонент вне Spec (в API зарезервировано); не управляет внешним load balancer для gRPC.

Установка: [COOKBOOK.md § TQE](COOKBOOK.md#queue-enterprise-tqe). On-call: [TROUBLESHOOTING.md § TQE/TCS](TROUBLESHOOTING.md#tqe--tcs).

**Values** (сводка по use cases):

```yaml
# charts/tarantool-queue
name: demo
config:
  groups:
    routers:
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
queues:
  - name: orders
    deduplicationMode: keep_latest
grpc:
  producerReplicas: 1
  consumerReplicas: 1
  consumerCapacity: 1000
backup:
  boxBackup:
    enabled: true
    schedule: "0 2 * * *"
  destination: s3://bucket/tqe
  s3SecretName: tqe-s3
scaleDownPolicy: Forbid
primaryUpdateMethod: recreate
```

Overlay gRPC: `charts/tarantool-queue/examples/grpc.yaml`.

---

## 18. Column Store (TCS)

**Проблема:** аналитическое column-oriented хранилище без router/vshard; нужен scheduler и manual failover.

**Use case:** `TcsCluster` CR → storage shards + etcd + aggregator roles + scheduler Deployment.

| Возможность | Как |
|-------------|-----|
| Платформа (storage, etcd, publish, bootstrap, upgrade) | SDK pipeline; **router выключен** |
| Aggregator roles | hooks → `app/aggregator_role`, `roles.metrics-export`, `roles.etcd_stateboard` |
| Scheduler | addon Deployment `:9999` + ConfigMap (`spec.scheduler`; в chart **enabled** по умолчанию) |
| Failover | `manual` (не election); optional `spec.manualLeaders` |
| Container command | product Mutator на `Handle` (образ TCS может требовать свой entrypoint) |
| Backup / restore | SDK full-only; **нет** vshard rebalance Job |
| Manager | `tcs-manager`, chart `tcs-operator` |

**Отличия от TDB/TQE:** storage-only topology, нет router pods и rebalance; PodRecovery в matrix — RO-only (manual failover product).

**Не делает:** router/TCM; не `box.ctl.promote` Jobs — лидерство через product manual failover semantics.

Установка: [COOKBOOK.md § TCS](COOKBOOK.md#column-store-tcs). Scheduler overlay: `charts/tarantool-columnstore/examples/scheduler.yaml`.

**Values** (сводка по use cases):

```yaml
# charts/tarantool-columnstore
name: demo
config:
  groups:
    storages:
      replicasets:
        replicaset-storage-0:
          instances:
            demo-storage-0-0: {}
            demo-storage-0-1: {}
        replicaset-storage-1:
          instances:
            demo-storage-1-0: {}
            demo-storage-1-1: {}
scheduler:
  enabled: true
  replicas: 1
  port: 9999
manualLeaders:
  storage-0: storage-0-0
backup:
  boxBackup:
    enabled: true
    schedule: "0 3 * * *"
  destination: s3://bucket/tcs
  s3SecretName: tcs-s3
scaleDownPolicy: Forbid
primaryUpdateMethod: recreate
persistence:
  storage:
    volumeSize: 32Gi
    storageClassName: fast-ssd
```

Overlay scheduler: `charts/tarantool-columnstore/examples/scheduler.yaml`.

---

## SDK pipeline (порядок)

Общий контур в `pkg/sdk/pipeline` (TDB / TQE / TCS). Продукт мапит CR → `cluster.Handle` (`Plat` + `Config` + `Ops` + hooks/addons).

```text
restore early (scaffold → member Jobs; блокирует остальное)
  → workloads ReconcileAll + recovery gates (PVC replace, pod bounce)
  → config publish → restore-creds → bootstrap
  → config restart → upgrade → rebalance → discover → backup
  → product addons (TDB: spaces+extrepl; TQE: gRPC; TCS: scheduler)
```

Roles — в `config.groups.*.roles` (chart / `spec.config` overlay); `roles_cfg` — product hooks. Детали SDK: [SDK_SPEC.md](SDK_SPEC.md), [ADR_OPERATOR_SDK.md](ADR_OPERATOR_SDK.md).

---

## Что оператор сознательно не делает

- Не качает произвольный код из интернета.
- Не RPM/systemd внутри pod.
- Не auto-retry Failed restore.
- Не полный Application Delivery UI (каталог Extensions) — только Spec/settings.
- Не invent promote/fence/drain Jobs — только chart-aligned TDB APIs + election failover.
- External replication — status-only без автоконфига сети.

---

## Related

- [COOKBOOK.md](COOKBOOK.md) — установка всех продуктов
- [OPERATOR.md](OPERATOR.md) — TDB runbook
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md) — TDB + TQE/TCS диагностика
- [ARCHITECTURE.md](ARCHITECTURE.md) — контракт, package ownership
- [SDK_SPEC.md](SDK_SPEC.md) — Handle model, pipeline, multi-product layout
- [BACKUP_RESTORE.md](BACKUP_RESTORE.md)
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md)
- [EXTERNAL_REPLICATION.md](EXTERNAL_REPLICATION.md)
