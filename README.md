# Tarantool data platform operators (Go / cntdb)

Kubernetes lifecycle operators для коммерческих продуктов Tarantool: один общий SDK (`pkg/sdk`) и четыре продуктовые линейки.

Home: [`infra/paas/data-platform/tdb-operator`](https://tarantool-operator).

**Docs:** [docs/README.md](docs/README.md) (навигация) · [ARCHITECTURE.md](docs/ARCHITECTURE.md) · [COOKBOOK.md](docs/COOKBOOK.md) (установка всех продуктов) · [RELEASE_GATE.md](docs/RELEASE_GATE.md)

## Зачем оператор

| Без оператора | С оператором |
|---------------|--------------|
| Вручную собирать router/storage/etcd/TCM, DNS, users, порядок старта | Один CR/Helm values → Pods + PVC + Services + credentials |
| Конфиг на каждом инстансе расходится | `config.yml` публикуется в etcd через `tt cluster publish` |
| vshard bootstrap / rebalance — скрипты и runbook | Jobs после Ready; scale с `Force` + rebalance Job |
| Rolling upgrade может убить primary | replicas first, optional switchover wait |
| Backup/restore — отдельные CronJob и fingerprint в голове | `spec.backup` / `spec.restore` в CR, fingerprint в status |
| «Почему не Ready?» — grep по подам | `status.phase`, `status.failure` с hint и fix |
| Четыре продукта — четыре разных пайплайна с нуля | Общий SDK pipeline + тонкий product layer |

Break-glass: annotate CR `…/reconciliationLoop=disabled` — reconcile pause без удаления кластера.

## Архитектура

```mermaid
flowchart TB
  subgraph input["Вход"]
    helm[Helm chart values]
    cr[Custom Resource Spec]
  end

  subgraph operator["Operator manager"]
    wh[Admission webhooks]
    pipe["pkg/sdk/pipeline"]
    addons[Product addons]
  end

  subgraph k8s["Kubernetes"]
    pods[Pods + PVC]
    svc[Services + PDB]
    jobs[Jobs + CronJobs]
    sec[Secrets + ConfigMaps]
  end

  subgraph dataplane["Data plane"]
    etcd[etcd cluster]
    tnt[Tarantool instances]
    tcm[TCM / scheduler / gRPC]
  end

  helm --> cr
  cr --> wh --> pipe
  pipe --> pods & svc & jobs & sec
  pipe --> addons
  addons --> tcm
  pods --> tnt
  sec --> etcd
  pipe -->|tt cluster publish| etcd
  tnt --> etcd
```

**Object model:** нет StatefulSet как source of truth — отдельные Pods со stable identity (`instance`, `role`, `shard`, `replica`). Подробнее: [ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Четыре продукта

| Продукт | CR Kind | Operator chart | Cluster chart | Manager |
|---------|---------|----------------|---------------|---------|
| **TarantoolDB** | `TdbCluster` + group CRs | `tdb-operator` | `tarantooldb` | `cmd/manager` / `manager-ce` / `manager-ee` |
| **Plain Tarantool** | `TdbCluster` (тот же) | `tdb-operator` | `tarantool-sample` | тот же |
| **Queue Enterprise (TQE)** | `TqeCluster` + group CRs | `tqe-operator` | `tarantool-queue` | `cmd/tqe-manager` |
| **Column Store (TCS)** | `TcsCluster` + group CRs | `tcs-operator` | `tarantool-columnstore` | `cmd/tcs-manager` |

TDB и plain — **один operator**, разные chart defaults. TQE и TCS — отдельные binary + CRD (разные API groups, можно ставить параллельно).

### Topology по продуктам

```mermaid
flowchart TB
  subgraph tdb["TarantoolDB / Plain"]
    direction LR
    R1[router] --- S1[storage shards]
    S1 --- E1[etcd]
    R1 --- TCM[TCM optional]
  end

  subgraph tqe["TQE"]
    direction LR
    R2[router] --- S2[storage + queues]
    S2 --- E2[etcd]
    R2 --- GRPC[gRPC prod/cons optional]
  end

  subgraph tcs["TCS"]
    direction LR
    S3[storage aggregators] --- E3[etcd]
    S3 --- SCH[scheduler :9999]
  end
```

| Продукт | Платформа (SDK) | Продуктовые addons |
|---------|-----------------|-------------------|
| **TarantoolDB** | router + storage + etcd + TCM; vshard bootstrap/rebalance | spaces, external replication |
| **Plain Tarantool** | то же, пустые `routerRoles`/`storageRoles`, prefix `/tnt` | — |
| **TQE** | router + storage + etcd; vshard | `spec.queues[]`, gRPC Producer/Consumer STS |
| **TCS** | storage + etcd, **без router**; manual failover | aggregator roles, scheduler Deployment |

## Reconcile pipeline

Общий control loop для **TDB / TQE / TCS** — `pkg/sdk/pipeline`. Продуктовый controller (validate, finalizer, webhooks, status) строит `cluster.Handle` из CR и вызывает `pipeline.Reconciler.Reconcile`.

### Обёртка controller (до pipeline)

```mermaid
flowchart TD
  start[watch / reconcile trigger] --> load[load CR from API]
  load --> pause{reconciliationLoop=disabled?}
  pause -->|да| stop[skip pipeline, status unchanged]
  pause -->|нет| fin[finalizer add/remove]
  fin --> val[validate Spec]
  val --> pipe[pipeline.Reconcile]
  pipe --> status[patch status + Ready invariants]
  status --> events[Events + failure catalog]
```

| Шаг | Что делает |
|-----|------------|
| **Pause** | Annotation `…/reconciliationLoop=disabled` — break-glass, ручные работы |
| **Finalizer** | Блокирует удаление CR пока не очищены owned resources |
| **Validate** | Webhook + reconcile guard; Spec read-only для controller |
| **Pipeline** | 5 фаз ниже |
| **Status** | `phase`, Ready/Progressing/Degraded, `status.failure`, unusable PVCs |

### 5 фаз pipeline

```mermaid
flowchart TB
  subgraph p1["① restore early"]
    r1[scaffold empty cluster / drain storage]
    r2[per-member restore Jobs]
    r1 --> r2
  end

  subgraph p2["② workloads + recovery"]
    g1[pvc-replace gate]
    g2[pod bounce gate]
    w1[credentials Secret]
    w2[etcd pods + PVC]
    w3[ConfigMap config.yml]
    w4[storage pods + PVC]
    w5[router pods]
    w6[TCM + Services + PDB]
    g1 --> g2 --> w1 --> w2 --> w3 --> w4 --> w5 --> w6
  end

  subgraph p3["③ config"]
    c1{restore active?}
    c2[tt cluster publish]
    c3[restore-creds Job]
    c4[vshard bootstrap Job]
    c1 -->|нет| c2 --> c3 --> c4
    c1 -->|да| defer[defer publish/bootstrap]
  end

  subgraph p4["④ post-config"]
    p4a[config restart rolling]
    p4b[rolling image upgrade]
    p4c[rebalance Job]
    p4d[discover primaries Job]
    p4e[backup CronJob reconcile]
    p4a --> p4b --> p4c --> p4d --> p4e
  end

  subgraph p5["⑤ product addons"]
    a1[TDB: spaces + extrepl]
    a2[TQE: gRPC STS]
    a3[TCS: scheduler Deployment]
  end

  p1 --> p2 --> p3 --> p4 --> p5
```

Код: `pkg/sdk/pipeline/pipeline.go` — порядок жёстко зафиксирован; каждая фаза может **вернуть requeue** и остановить проход до завершения Job/gate.

### Фаза ① — restore early

**Когда:** `spec.restore.enabled=true`.

| Этап | Поведение |
|------|-----------|
| Create-from-restore | Пустой кластер (PVC + pods) → stop storage → member Jobs монтируют PVC |
| Live cluster restore | PVC/pods уже есть → сразу stop + member Jobs |
| Блокировка | Пока restore Jobs **Running** — pipeline **не идёт** в publish/bootstrap/post |
| Успех | Annotation `restore-fingerprint`; далее фаза ③ (restore-creds → bootstrap) |
| Провал | `status.failure` RestoreFailed; retry через `restore-retry` annotation |

### Фаза ② — workloads + recovery gates

**Recovery gates** (перед `ReconcileAll`):

| Gate | Триггер | Действие |
|------|---------|----------|
| **pvc-replace** | CR annotation `pvc-replace=<pvc-name>` | delete pod → delete PVC → recreate empty volume |
| **pod bounce** | storage/router pod Failed/NodeLost, PVC usable | delete pod (cooldown 2m), kube пересоздаёт |

**`ReconcileAll`** (`pkg/sdk/workload/reconcile.go`) — строгий порядок:

```text
credentials → etcd → ConfigMap (config.yml placeholders)
  → storage (parallel per shard, budget 1 pod delete/reconcile)
  → router → TCM → managed Services → PDBs
```

| Компонент | Создаёт |
|-----------|---------|
| credentials | owned `{instance}-tdb-credentials` из `passwordSecretRef` |
| etcd | pods + PVC, headless Service |
| ConfigMap | `config.yml` (placeholders; publish позже) |
| storage/router | pods + PVC (data/wal), Instance Manager PID 1 |
| TCM | optional UI pod + Secret |
| Services/PDB | headless DNS, access/metrics, disruption budget |

**Оптимизация:** если topology/images/volumes/TLS/modules/password secret не изменились (workloads fingerprint) и кластер Ready — `ReconcileAll` может быть пропущен до resync (~30m).

**Budget:** max **1** Spec-driven pod recreate за reconcile (scale-up creates не лимитируются). Если лимит — `WorkloadsIncomplete` + requeue.

### Фаза ③ — config publish → restore-creds → bootstrap

Выполняется только когда workloads стабильны и **нет активного restore**.

| Шаг | Job / действие | `status` reason |
|-----|----------------|-----------------|
| **publish** | `tt cluster publish` → etcd | `PublishingConfig` |
| **restore-creds** | `passwd` admin/client/`credentials.users` после restore | `RestoreCreds` |
| **bootstrap** | vshard bootstrap (если `Hooks.BootstrapEnabled()`) | `Bootstrapping` |

**Config restart** (memtx↓, `wal_mode`) — уже в фазе ④, после observe Ready.

**По продуктам:**

| Продукт | bootstrap | publish roles |
|---------|-----------|---------------|
| TDB / plain / TQE | да (vshard) | hooks → CRUD/queues/… |
| TCS | **нет** vshard | aggregator + etcd_stateboard |

### Фаза ④ — post-config

После `observeReady` — только если pods в нужном состоянии:

| Шаг | Что делает | Когда пропускается |
|-----|------------|-------------------|
| **config restart** | rolling restart router/storage | нет pending restart |
| **upgrade** | replicas first, optional switchover wait | `DisableUpgrade` / image match |
| **rebalance** | vshard rebalance Job | TCS; scale-down Forbid без Force |
| **discover** | Job → `status.primaries` | Scheme nil (тесты) |
| **backup** | reconcile CronJob `backup-box` | `spec.backup` off |

Каждый in-progress шаг → `SetProgressing` + **requeue** (не переходит к следующему, пока Job не завершён).

### Фаза ⑤ — product addons

| Продукт | Addons (`operators/*/addons`) |
|---------|-------------------------------|
| **TDB** | spaces Job, external replication status |
| **TQE** | gRPC Producer/Consumer StatefulSets |
| **TCS** | scheduler Deployment `:9999` |

Addons идут **после** platform Ready gates — не блокируют создание etcd/storage.

### Handle model (вход pipeline)

```text
cluster.Handle
├── Plat   — topology, images, persistence, placement, recovery policies
├── Config — config.yml knobs, roles overrides (hooks)
├── Ops    — backup + restore (zero = off)
├── Hooks  — BootstrapEnabled, roles_cfg, product defaults
└── Product — opaque; SDK не type-assert (addons читают сами)
```

Adapt: `operators/{tdb,tqe,tcs}/adapt` — CR → Handle. Спека: [SDK_SPEC.md](docs/SDK_SPEC.md).

### Инварианты и блокировки Ready

| Правило | Почему |
|---------|--------|
| `Ready=False` при `status.unusablePVCs` | Lost PVC — не маскировать поломку |
| `Ready=False` при active rebalance | buckets в движении |
| `Ready=False` при restore in progress | данные ещё не на месте |
| Spec read-only | controller пишет только **status** |
| Jobs placement | наследуют storage nodeSelector/tolerations |
| Workloads fingerprint | topology, images, volumes, TLS, modules, password secret, IM image |

### Что смотреть в runtime

```bash
# фаза / причина
kubectl -n tdb-demo get tdbcluster demo -o jsonpath='{.status.phase}{"\n"}{.status.conditions}{"\n"}'

# активные Jobs pipeline
kubectl -n tdb-demo get jobs -l app.kubernetes.io/instance=demo

# failure + fix hint
kubectl -n tdb-demo get tdbcluster demo -o jsonpath='{.status.failure}'
```

| `status` reason (примеры) | Объект |
|---------------------------|--------|
| `Restoring` / `RestoreCreds` | restore / restore-creds Jobs |
| `PublishingConfig` / `Bootstrapping` | publish / bootstrap Jobs |
| `Upgrading` / `Rebalancing` | upgrade / rebalance Jobs |
| `Recovery` | pvc-replace / pod bounce |
| `WorkloadsIncomplete` | pod delete budget |

Полная матрица: [TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) · сценарии: [USE_CASES.md](docs/USE_CASES.md) · контракт: [ARCHITECTURE.md §3](docs/ARCHITECTURE.md#3-reconcile-pipeline).

Jobs image (tt+kubectl+rclone): `--jobs-image` / `TDB_JOBS_IMAGE` / `spec.jobsImage` / annotation `…/jobs-image`.  
Default: `…/tarantool-tt-2.14.0-redos8:v0.1.0` (chart `jobsImage`).

## Примеры: от values до Ready

Шаблон для любого продукта:

```bash
export KUBECONFIG=~/.kube/config KUBE_CONTEXT=my-cluster

# 1) operator (CRD + manager)
helm --kube-context "$KUBE_CONTEXT" upgrade --install <op> ./charts/<operator-chart> \
  -n <op-ns> --create-namespace

# 2) cluster CR
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/<cluster-chart> \
  -n <demo-ns> --create-namespace -f my-values.yaml

# 3) дождаться Ready
kubectl --context "$KUBE_CONTEXT" -n <demo-ns> get <cr-short> demo -w
```

### TarantoolDB

Минимальный `my-tdb.yaml`:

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
    routers:
      replicasets:
        replicaset-router-0:
          instances:
            demo-router-0-0: {}
storage:
  persistence:
    storageClassName: standard
    dataSize: 10Gi
tcm:
  enabled: true
```

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator \
  -n tdb-system --create-namespace \
  --set rbac.secretNamespaces[0]=tdb-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb \
  -n tdb-demo --create-namespace -f my-tdb.yaml

kubectl --context "$KUBE_CONTEXT" -n tdb-demo wait --for=condition=Ready tdbcluster/demo --timeout=15m
```

HA + backup overlay: `charts/tarantooldb/examples/full-features.yaml`.

### Plain Tarantool

Тот же operator, chart без CRUD/vshard bootstrapper ролей:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator \
  -n tdb-system --create-namespace \
  --set rbac.secretNamespaces[0]=tnt-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-sample \
  -n tnt-demo --create-namespace
```

### Queue Enterprise (TQE)

Очереди + optional gRPC:

```yaml
# my-tqe.yaml (фрагмент)
queues:
  - name: orders
grpc:
  producerReplicas: 1
  consumerReplicas: 1
```

```bash
docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .

helm --kube-context "$KUBE_CONTEXT" upgrade --install tqe-op ./charts/tqe-operator \
  -n tqe-system --create-namespace

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-queue \
  -n tqe-demo --create-namespace \
  -f charts/tarantool-queue/examples/grpc.yaml

kubectl --context "$KUBE_CONTEXT" -n tqe-demo wait --for=condition=Ready tqecluster/demo --timeout=15m
```

### Column Store (TCS)

Storage-only + scheduler:

```yaml
# my-tcs.yaml (фрагмент)
scheduler:
  enabled: true
  replicas: 1
manualLeaders:
  storage-0: storage-0-0
```

```bash
docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .

helm --kube-context "$KUBE_CONTEXT" upgrade --install tcs-op ./charts/tcs-operator \
  -n tcs-system --create-namespace

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-columnstore \
  -n tcs-demo --create-namespace \
  -f charts/tarantool-columnstore/examples/scheduler.yaml

kubectl --context "$KUBE_CONTEXT" -n tcs-demo wait --for=condition=Ready tcscluster/demo --timeout=15m
```

Поставить **все четыре** в один kube: `./scripts/charts-kind-install.sh` или [COOKBOOK.md § Все приложения](docs/COOKBOOK.md#все-приложения).

## Типичные сценарии

| Задача | Куда | Продукт |
|--------|------|---------|
| Поднять кластер из Spec | [USE_CASES §1](docs/USE_CASES.md#1-создание-кластера) | TDB, TQE, TCS |
| Config publish в etcd | [§2](docs/USE_CASES.md#2-конфигурация-и-publish) | все |
| Bootstrap vshard | [§3](docs/USE_CASES.md#3-bootstrap-vshard) | TDB, TQE |
| Scale / rebalance buckets | [§4](docs/USE_CASES.md#4-масштабирование-и-rebalance) | TDB, TQE |
| Rolling upgrade | [§5](docs/USE_CASES.md#5-rolling-upgrade) | все |
| Backup CronJob → S3 | [ниже § Backup](#backup--s3) · [BACKUP_RESTORE.md](docs/BACKUP_RESTORE.md) | все |
| Restore из S3 + restore-creds | [ниже § Restore](#restore-из-s3) | все |
| PVC Lost / replace / pod bounce | [ниже § PVC](#pvc-retain-unusable-replace) · [§14](docs/USE_CASES.md#14-pvc-lifecycle) | все |
| TLS (BYO Secret / managed) | [ниже § TLS](#tls) · [§2](docs/USE_CASES.md#2-конфигурация-и-publish) | все |
| Credentials / S3 secrets | [ниже § Credentials](#credentials) · [§8](docs/USE_CASES.md#8-credentials) | все |
| Очереди + gRPC | [§18](docs/USE_CASES.md#18-queue-enterprise-tqe) | TQE |
| Scheduler + manual leaders | [§19](docs/USE_CASES.md#19-column-store-tcs) | TCS |
| Plain без CRUD roles | [§17](docs/USE_CASES.md#17-plain-tarantool-tarantool-sample) | plain |
| On-call: не Ready | [TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | TDB + TQE/TCS |

## Операционные сценарии

Типовые day-2 задачи: backup/restore, тома, TLS, секреты. Детали — [BACKUP_RESTORE.md](docs/BACKUP_RESTORE.md), [USE_CASES §6–8,14](docs/USE_CASES.md), [TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md).

```mermaid
flowchart TB
  subgraph backup["Backup (расписание)"]
    cron[CronJob backup-box] --> member[member Jobs per storage]
    member --> s3[(S3 / MinIO)]
  end

  subgraph restore["Restore (one-shot)"]
    spec[spec.restore.enabled] --> stop[stop storage pods]
    stop --> rjob[per-member restore Jobs]
    rjob --> creds[restore-creds Job]
    creds --> boot[bootstrap + Ready]
  end

  subgraph pvc["PVC recovery"]
    lost[Lost / битый том] --> unusable[UnusablePVC → не Ready]
    unusable --> choice{данные нужны?}
    choice -->|да| restore
    choice -->|нет| replace[annotate pvc-replace]
    replace --> empty[новый пустой том]
  end

  s3 -.->|archive| rjob
```

### Backup → S3

**Задача:** nightly `box.backup` на storage masters, артефакты в object storage (CSI-safe: exec в pod, без co-mount RWO).

1. Создать S3 Secret **вне Helm** (ключи не в values):

```bash
kubectl -n tdb-demo create secret generic demo-tdb-s3 \
  --from-literal=AWS_ACCESS_KEY_ID=minio \
  --from-literal=AWS_SECRET_ACCESS_KEY=minio123 \
  --from-literal=RCLONE_S3_ENDPOINT=http://minio.minio.svc:9000 \
  --from-literal=RCLONE_S3_PROVIDER=Minio \
  --from-literal=RCLONE_S3_FORCE_PATH_STYLE=true
```

2. Включить backup в values:

```yaml
backup:
  destination: s3://tarantooldb/demo      # уже папка, без лишнего prefix
  s3SecretName: demo-tdb-s3
  boxBackup:
    enabled: true
    schedule: "0 22 * * *"
    retentionCount: 10
```

3. Проверка:

```bash
kubectl -n tdb-demo get cronjob -l app.kubernetes.io/instance=demo | grep backup-box
kubectl -n tdb-demo logs job/demo-backup-box-<run>   # orchestrator
```

Overlay: `charts/tarantooldb/examples/backup-box-only.yaml`. TQE/TCS — тот же SDK, поля `backup` в cluster chart.

### Restore из S3

**Задача:** поднять кластер из бэкапа (portal model: пустые PVC → stop → restore Jobs → пароли → bootstrap).

```yaml
restore:
  enabled: true
  destination: s3://tarantooldb/demo   # или наследует spec.backup.destination
  s3SecretName: demo-tdb-s3
  kind: box
  includeWal: true
  # archive: ""   # пусто → latest из latest-box.json
```

```mermaid
sequenceDiagram
  participant CR as TdbCluster CR
  participant Op as Operator
  participant Job as restore member Jobs
  participant Creds as restore-creds Job
  participant TNT as storage pods

  CR->>Op: spec.restore.enabled=true
  Op->>Job: stop storage, mount PVC, rclone from S3
  Job-->>Op: Succeeded + restore-fingerprint annotation
  Op->>Creds: passwd admin/client/credentials.users
  Creds-->>Op: restore-creds-fingerprint
  Op->>TNT: recreate pods, bootstrap, Ready
```

**После restore:** snapshot хранит **хеши паролей донора** — оператор принудительно выставляет пароли из текущих Secrets (`restore-creds` Job). Логи:

```bash
kubectl -n tdb-demo logs -l tarantool.example.org/job=restore-creds
```

**Failed member Job** — не auto-retry; annotate CR:

```yaml
metadata:
  annotations:
    tarantool.example.org/restore-retry: "s3://…|demo-tdb-s3||box|true"
    # значение = dest|secret|archive|kind|includeWal (как restore-fingerprint)
```

Pipeline **блокируется** пока restore не завершён или не провалился явно.

### PVC: retain, unusable, replace

| Ситуация | Поведение | Действие |
|----------|-----------|----------|
| Удалили CR | `pvcRetention: retain` (default) — PVC остаются | re-attach вручную или новый CR |
| Полный cleanup | `pvcRetention: delete` | PVC удаляются с CR |
| PVC `Lost` / битый том | `UnusablePVC` в status, **Ready=False** | не recreate вслепую |
| Нужен **пустой** том на реплике | annotate `pvc-replace` | restore из backup или осознанная потеря данных |
| Pod Failed/NodeLost, том OK | pod bounce (auto) | оператор удалит pod → kube пересоздаст |

```yaml
pvcRetention: retain    # retain | delete
```

**Замена тома** (осознанно, данные на реплике будут потеряны):

```bash
# узнать имя PVC реплики
kubectl -n tdb-demo get pvc -l app.kubernetes.io/instance=demo

# annotate CR — оператор: delete pod → delete PVC → recreate empty volume
kubectl -n tdb-demo annotate tdbcluster demo \
  tarantool.example.org/pvc-replace=data-demo-storage-0-1 --overwrite
```

Если PVC помечен `pvc-unusable: "true"` — replace снимает флаг и удаляет том. Matrix e2e: `Test_PVCReplace`, `Test_PodRecovery`.

### TLS

**Задача:** включить TLS на iproto/listen без ручного правления каждым инстансом.

**BYO Secret** (рекомендуется в prod):

```bash
kubectl -n tdb-demo create secret tls demo-tls \
  --cert=server.crt --key=server.key
```

```yaml
tls:
  enabled: true
  existingSecret: demo-tls    # tls.crt / tls.key
```

**Operator-managed** — `existingSecret` пустой, оператор создаст self-signed (smoke/dev).

**Как работает:** TLS попадает в `config.yml` → `tt cluster publish` → при смене memtx↓ или `wal_mode` — rolling restart. Ошибки: `ConfigPublishFailed` / `CNTDBError` — см. [TROUBLESHOOTING § TLS](docs/TROUBLESHOOTING.md).

Matrix e2e: `Test_TLS` (все продукты).

### Credentials

**Правило:** пароли **только** через `passwordSecretRef` — plaintext в Spec/webhook отвергается.

**Client user** (все cluster charts):

```yaml
clientPasswordSecret:
  create: true              # chart → Secret {name}-client-password
  key: password
# create: false + name: my-precreated-secret  # BYO
```

Оператор копирует в owned `{instance}-tdb-credentials` для Jobs и pods.

**Extra users** (warehouse и т.д.) — `credentials.users` на product CR (`TdbCluster`):

```yaml
credentials:
  users:
    warehouse:
      passwordSecretRef:
        name: demo-warehouse-password
        key: password
      roles: [super]
```

**TQE gRPC** producer/consumer — pre-create Secrets; warehouse users в product hooks (`grpcUserSecrets` в chart для chart-managed gRPC creds).

**S3 для backup/restore** — отдельный Secret (`s3SecretRef` / `s3SecretName` в chart), keys: `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `RCLONE_S3_ENDPOINT`, …

**После restore** пароли в box ≠ Secrets в kube до успеха `restore-creds` — не паниковать при первом `auth failed`, смотреть Job выше.

## Reconcile mode

| Mode | Behavior |
|------|----------|
| `cntdb` (**default**) | Go owns Pod/PVC/Service/Job lifecycle |

Flag: `--reconcile-mode` / chart `reconcileMode`.

## Docs

| Doc | Topic |
|-----|--------|
| [docs/README.md](docs/README.md) | **Навигация**: все 4 приложения |
| [docs/COOKBOOK.md](docs/COOKBOOK.md) | **Установка** в kube (kubeconfig, helm, образы) |
| [charts/README.md](charts/README.md) | Standalone Helm charts |
| [docs/USE_CASES.md](docs/USE_CASES.md) | Capabilities: TDB + TQE/TCS |
| [docs/OPERATOR.md](docs/OPERATOR.md) | Runbook (TDB) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Контракт, SDK, все продукты |
| [docs/SDK_SPEC.md](docs/SDK_SPEC.md) | Handle model, pipeline |
| [docs/BACKUP_RESTORE.md](docs/BACKUP_RESTORE.md) | `spec.backup` / `spec.restore`, S3 |
| [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | On-call: TDB + TQE/TCS |
| [QUALITY.md](QUALITY.md) | Verification contour |
| [test/e2e/README.md](test/e2e/README.md) | Fake + kind e2e |

## Standalone install

```bash
make charts-lint
./scripts/charts-kind-install.sh          # kind / текущий context
# corp-image matrix на Docker Desktop:
export KUBE_CONTEXT=docker-desktop USE_LOCAL_OPERATOR=1
make e2e-matrix
```

См. [test/matrix/README.md](test/matrix/README.md) и [charts/README.md](charts/README.md).

## Dev / verify

```bash
make tidy generate
make check              # generate + vet + test + glint + lint + verify-crd
make glint-readability  # advisory medium+ debt (readability/DRY)
make e2e                # fake-client contracts
make e2e-kind           # SKIP if kind missing
make e2e-matrix         # manual Helm+kube data-survival matrix (NOT CI)
make build
```

## Release image (git tag → stage → prod)

Prod does **not** rebuild: it promotes `stage:$IMAGE_TAG` → `prod:$IMAGE_TAG` (+ `:latest`).  
`IMAGE_TAG` comes from `vkcs-versioner` (must not end in `.dev`).

```bash
git checkout master && git pull
git tag -a v0.2.0 -m "tdb-operator v0.2.0"
git push origin v0.2.0
```

In the **tag** pipeline:

1. `build:image:stage` — **auto** → `$DOCKER_STAGE_PUBLIC/$CI_PROJECT_PATH:$IMAGE_TAG`
2. `build:image:prod` — **manual** (after stage) → `$DOCKER_PROD_PUBLIC/$CI_PROJECT_PATH:$IMAGE_TAG` (+ `latest`)

Branch pipelines still have stage-only (manual). Check the job log line `Image tag: …` for the exact digest name.

Criteria map: [QUALITY.md](QUALITY.md) (readability / duplicates / clarity → glint + golangci).
