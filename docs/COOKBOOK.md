# Cookbook: установка charts в любой Kubernetes

Пошаговая инструкция для smoke-тестов. **Точка входа — kubeconfig**: выбираете файл и context, все `kubectl` / `helm` идут в этот кластер.

«Зачем» — [USE_CASES.md](USE_CASES.md) (TDB). Навигация по всем docs — [README.md](README.md). API runbook — [OPERATOR.md](OPERATOR.md). Values — `charts/*/values.yaml`, [charts/README.md](../charts/README.md).

---

## Работа через kubeconfig

### 1. Выбрать кластер

```bash
# файл kubeconfig (можно несколько через двоеточие)
export KUBECONFIG=~/.kube/config          # или /path/to/team-stage.yaml

# имя context внутри файла — посмотреть:
kubectl config get-contexts

# переключиться (рекомендуется в начале сессии)
export KUBE_CONTEXT=team-stage-01        # подставьте своё имя
kubectl config use-context "$KUBE_CONTEXT"
```

Альтернатива — флаг на каждую команду (удобно в CI):

```bash
kubectl --context "$KUBE_CONTEXT" get nodes
helm --kube-context "$KUBE_CONTEXT" upgrade --install …
```

Matrix e2e в репозитории использует ту же переменную `KUBE_CONTEXT` — см. [`test/matrix/harness/setup.go`](../test/matrix/harness/setup.go).

### 2. Проверить, что кластер готов

```bash
kubectl --context "$KUBE_CONTEXT" cluster-info
kubectl --context "$KUBE_CONTEXT" get nodes
kubectl --context "$KUBE_CONTEXT" get storageclass

# права на install (должны пройти без Forbidden)
kubectl --context "$KUBE_CONTEXT" auth can-i create deployments -n default
kubectl --context "$KUBE_CONTEXT" auth can-i create customresourcedefinitions
```

| Проверка | Если не так |
|----------|-------------|
| Nodes `Ready` | починить кластер / VPN |
| Есть **default** StorageClass или вы знаете имя SC | задать `storage.persistence.storageClassName` в cluster chart |
| `auth can-i` → yes | попросить RBAC у админов кластера |
| Ноды **тянут** образы из registry | `docker login` + `imagePullSecrets` (см. ниже) |

Локально charts:

```bash
helm lint ./charts/tdb-operator ./charts/tarantooldb
```

### 3. Образы в выбранном кластере

| Сценарий | Что делать |
|----------|------------|
| **Удалённый / corp kube** | Образы в registry, доступном **нодам**. Helm `--set image.repository=…` / `imageRegistry=…` — см. [§ Образы](#образы). Логин: `docker login registry-gitlab.corp.mail.ru`, при необходимости `imagePullSecrets` в operator/cluster chart. |
| **kind / minikube / Docker Desktop** | Можно `docker build` + `kind load docker-image …` (образы только на ноде kind). Или те же registry URL, если нода имеет pull. |

`kind load` **не нужен**, если в helm указаны полные пути из registry и ноды их качают.

### 4. Установка (шаблон для любого продукта)

Переменные сессии (подставьте свои NS):

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=team-stage-01

export OP_NS=tdb-system          # operator namespace
export APP_NS=tdb-demo           # cluster CR namespace
export OP_RELEASE=tdb-op
export APP_RELEASE=demo
```

**TDB** — operator, затем cluster:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install "$OP_RELEASE" ./charts/tdb-operator \
  -n "$OP_NS" --create-namespace --wait --timeout 3m \
  --set "rbac.secretNamespaces[0]=${APP_NS}" \
  --set imageRegistry=push-stage-public-registry.infra.devmail.ru \
  --set image.repository=infra/paas/data-platform/data-images/tarantooldb-operator-0.1.0-redos8 \
  --set image.tag=v0.1.0 \
  --set jobsImage.repository=infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8 \
  --set jobsImage.tag=v0.1.0

helm --kube-context "$KUBE_CONTEXT" upgrade --install "$APP_RELEASE" ./charts/tarantooldb \
  -n "$APP_NS" --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0 \
  --set storage.persistence.storageClassName=standard    # если нет default SC

kubectl --context "$KUBE_CONTEXT" -n "$APP_NS" wait --for=condition=Ready tdbcluster/"$APP_RELEASE" --timeout=20m
kubectl --context "$KUBE_CONTEXT" -n "$APP_NS" get tdbcluster,pods,pvc
```

Скрипт-обёртка (использует **текущий** context из kubeconfig — перед запуском сделайте `kubectl config use-context`):

```bash
export KUBECONFIG=~/.kube/config
kubectl config use-context "$KUBE_CONTEXT"
OP_NS=tdb-system APP_NS=tdb-demo ./scripts/charts-kind-install.sh \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0
```

### 5. Несколько кластеров / продуктов

Один kubeconfig-файл — разные context'ы:

```bash
# stage TDB
export KUBE_CONTEXT=stage-west
kubectl config use-context "$KUBE_CONTEXT"
helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator -n tdb-system --create-namespace …

# stage TQE (тот же кластер, другой NS)
helm --kube-context "$KUBE_CONTEXT" upgrade --install tqe-op ./charts/tqe-operator -n tqe-system --create-namespace
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace …
```

Другой кластер — другой файл:

```bash
export KUBECONFIG=~/.kube/prod.yaml
export KUBE_CONTEXT=prod-main
kubectl config use-context "$KUBE_CONTEXT"
# … те же helm-команды
```

### 6. Удаление

```bash
helm --kube-context "$KUBE_CONTEXT" uninstall "$APP_RELEASE" -n "$APP_NS"
helm --kube-context "$KUBE_CONTEXT" uninstall "$OP_RELEASE" -n "$OP_NS"
# CRD останется, если crds.keep: true (default)
```

---

## Карта charts

| Chart | Что ставит |
|-------|------------|
| [`charts/tdb-operator`](../charts/tdb-operator/) | CRD + lifecycle Deployment + RBAC (**TDB** и plain Tarantool) |
| [`charts/tarantooldb`](../charts/tarantooldb/) | `TdbCluster` + group CRs (роли CRUD/dictionary) |
| [`charts/tarantool-sample`](../charts/tarantool-sample/) | тот же Kind, defaults plain Tarantool (`/tnt`, пустые roles) |
| [`charts/tqe-operator`](../charts/tqe-operator/) | CRD + TQE manager |
| [`charts/tarantool-queue`](../charts/tarantool-queue/) | `TqeCluster` CR (+ optional gRPC) |
| [`charts/tcs-operator`](../charts/tcs-operator/) | CRD + TCS manager |
| [`charts/tarantool-columnstore`](../charts/tarantool-columnstore/) | `TcsCluster` CR (+ scheduler) |

Библиотеки `tarantool-base-operator` / `tarantool-base-app` отдельно не ставятся — подтягиваются как Helm dependencies.

Порядок всегда один: **operator chart → cluster chart** в namespace приложения.

---

## Все приложения

В репозитории четыре продуктовых линейки. Все используют общий **SDK** (`pkg/sdk/pipeline`): workloads, config publish, backup, recovery. Продуктовая логика — в `operators/{tdb,tqe,tcs}` (hooks, addons, CRD).

| Продукт | CR Kind | Operator chart | Cluster chart | Manager binary |
|---------|---------|----------------|---------------|----------------|
| **TarantoolDB** | `TdbCluster` | `tdb-operator` | `tarantooldb` | `cmd/manager` (`tdb-operator`) |
| **Plain Tarantool** | `TdbCluster` (тот же) | `tdb-operator` | `tarantool-sample` | тот же |
| **Queue Enterprise (TQE)** | `TqeCluster` | `tqe-operator` | `tarantool-queue` | `cmd/tqe-manager` |
| **Column Store (TCS)** | `TcsCluster` | `tcs-operator` | `tarantool-columnstore` | `cmd/tcs-manager` |

TDB и plain Tarantool — **один operator**, различаются chart defaults (roles, etcd prefix). TQE и TCS — **отдельные manager** и CRD.

### TarantoolDB

Коммерческий Tarantool DB: vshard, CRUD/dictionary roles, TCM, spaces, external replication.

| | |
|--|--|
| Topology | storage shards × RF + router + etcd (+ TCM) |
| Роли в config | `roles.crud-*`, `dictionary.*`, `app.vshard_bootstrapper` (defaults chart) |
| Product addons | spaces Job, external replication status |
| App image | см. [§ Образы приложений](#образы-приложений) → TDB / plain Tarantool |

```bash
# Минимальный пример — только с kind load или своими образами в registry; иначе см. § kubeconfig п.4
helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator \
  -n tdb-system --create-namespace \
  --set rbac.secretNamespaces[0]=tdb-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace

kubectl --context "$KUBE_CONTEXT" -n tdb-demo wait --for=condition=Ready tdbcluster/demo --timeout=15m
```

CE file config overlay:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo \
  --create-namespace -f charts/tarantooldb/examples/ce.yaml

kubectl --context "$KUBE_CONTEXT" -n tdb-demo wait --for=condition=Ready tdbcluster/demo --timeout=20m
kubectl --context "$KUBE_CONTEXT" -n tdb-demo get tdbcluster,tdbstorage,tdbrouters,pods
```

Release criteria: [RELEASE_GATE.md](RELEASE_GATE.md).

`rbac.secretNamespaces` — **обязателен**, когда CR живёт **не** в NS operator'а: lifecycle читает `{name}-client-password` в NS кластера. Пустой список → Role только в NS релиза operator chart (single-ns install). Helper `tdb-operator.secretNamespaces` подставляет release NS, если список пуст — см. [`charts/tdb-operator/templates/_helpers.tpl`](../charts/tdb-operator/templates/_helpers.tpl).

Runtime knobs (log/memtx/wal/…) — только `config.global` в values/CR; secrets и topology keys в overlay отклоняются webhook'ом. Невалидный assembled config → `InvalidConfig` в status до publish.

### Plain Tarantool (`tarantool-sample`)

Тот же CR `TdbCluster` и тот же `tdb-operator`, но без продуктовых ролей TDB:

| | TDB | plain TNT | TQE | TCS |
|--|--|--|--|--|
| Отличия от TDB | product roles в `config.groups` | пустые roles | queues + gRPC | storage-only, manual failover |
| Topology SSOT | `config.groups.*.replicasets/instances` | то же | то же | storages only |
| Group CR sync | `TdbCluster` → `TdbStorage`/`TdbRouters` | то же | `TqeCluster` → `TqeStorage`/`TqeRouters` | `TcsCluster` → `TcsAggregator` |

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator \
  -n tdb-system --create-namespace \
  --set rbac.secretNamespaces[0]=tnt-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-sample -n tnt-demo --create-namespace

kubectl --context "$KUBE_CONTEXT" -n tnt-demo wait --for=condition=Ready tdbcluster/demo --timeout=15m
```

### Queue Enterprise (TQE)

Очереди на Tarantool + optional gRPC producer/consumer.

| | |
|--|--|
| Topology SSOT | `config.groups` (storages + routers + etcd) |
| Group CR sync | `TqeCluster` → `TqeStorage`/`TqeRouters` |
| Product addons | gRPC Producer/Consumer (STS), очереди в `spec.queues` |
| gRPC overlay | `charts/tarantool-queue/examples/grpc.yaml` |
| App image | см. [§ Образы приложений](#образы-приложений) → TQE |

```bash
docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .

helm --kube-context "$KUBE_CONTEXT" upgrade --install tqe-op ./charts/tqe-operator -n tqe-system --create-namespace
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace \
  -f charts/tarantool-queue/examples/grpc.yaml

kubectl --context "$KUBE_CONTEXT" -n tqe-demo wait --for=condition=Ready tqecluster/demo --timeout=15m
```

### Column Store (TCS)

Аналитическое хранилище: storage-only (без router), manual failover, scheduler.

| | |
|--|--|
| Topology | storage shards × RF + etcd; **router выключен** |
| Failover | `manual` (не election) |
| Product addons | scheduler Deployment `:9999` (в chart **включён** по умолчанию) |
| Нет vshard rebalance | backup/restore есть, rebalance — нет |
| App image | см. [§ Образы приложений](#образы-приложений) → TCS |

```bash
docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .

helm --kube-context "$KUBE_CONTEXT" upgrade --install tcs-op ./charts/tcs-operator -n tcs-system --create-namespace
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-columnstore -n tcs-demo --create-namespace

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-columnstore -n tcs-demo --create-namespace \
  -f charts/tarantool-columnstore/examples/scheduler.yaml

kubectl --context "$KUBE_CONTEXT" -n tcs-demo wait --for=condition=Ready tcscluster/demo --timeout=15m
```

### Общее для всех приложений

| Компонент | Поведение |
|-----------|-----------|
| etcd | pods + PVC; config в etcd через `tt cluster publish` |
| Jobs image | `tt` + `rclone` + `kubectl` — bootstrap, publish, backup, restore |
| Credentials | chart создаёт Secret с паролем (`clientPasswordSecret.create: true`); plaintext в values **нельзя** |
| PVC | `storage.persistence.storageClassName` — если в кластере нет default StorageClass |
| Webhook | по умолчанию **выключен** (удобно для kind) |
| Backup | full-only (`boxBackup` / `spec.backup`); см. [BACKUP_RESTORE.md](BACKUP_RESTORE.md) |

Поставить **все четыре** в один kube (разные namespace) — можно параллельно; конфликтов CRD нет (разные API groups).

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=my-cluster
kubectl config use-context "$KUBE_CONTEXT"
./scripts/charts-kind-install.sh
# TQE/TCS — helm-команды выше в своих NS
```

---

## Образы

Три слоя: **operator** (этот репозиторий), **app** (продукт Tarantool), **platform** (jobs + etcd). Ниже — откуда каждый берётся в коде.

### Operator images (этот репозиторий)

Собираются из корневого [`Dockerfile`](../Dockerfile) (base: `stage-registry.infra.devmail.ru/external/redos:8.0c`, builder: `…/go-builder:1.25-redos8`). CI пушит в `$DOCKER_STAGE_PUBLIC/$CI_PROJECT_PATH` — см. [`.gitlab-ci.yml`](../.gitlab-ci.yml).

| Продукт | Локальная сборка | Бинарь в образе | Chart `image.repository:tag` |
|---------|------------------|-----------------|------------------------------|
| TDB / plain Tarantool | `docker build -t tdb-operator:dev .` | `/manager`, `/tdb-im` | `tdb-operator:dev` — [`charts/tdb-operator/values.yaml`](../charts/tdb-operator/values.yaml) |
| TQE | `docker build --build-arg ENTRYPOINT=/tqe-manager -t tqe-operator:dev .` | `/tqe-manager` | `tqe-operator:dev` — [`charts/tqe-operator/values.yaml`](../charts/tqe-operator/values.yaml) |
| TCS | `docker build --build-arg ENTRYPOINT=/tcs-manager -t tcs-operator:dev .` | `/tcs-manager` | `tcs-operator:dev` — [`charts/tcs-operator/values.yaml`](../charts/tcs-operator/values.yaml) |

Matrix e2e (corp registry, если не `USE_LOCAL_OPERATOR=1`):

```text
push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tarantooldb-operator-0.1.0-redos8:v0.1.0
push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tqe-operator-0.1.0-redos8:v0.1.0
push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tcs-operator-0.1.0-redos8:v0.1.0
```

Источник env-defaults: [`test/matrix/harness/product.go`](../test/matrix/harness/product.go) (`OPERATOR_REPO`, `TQE_OPERATOR_REPO`, `TCS_OPERATOR_REPO`).

### Platform images (jobs + etcd)

| Компонент | Chart default (kind) | Откуда в corp / matrix |
|-----------|----------------------|-------------------------|
| **Jobs** (`tt` + `rclone` + `kubectl`) | `jobsImage.repository: infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8`, `tag: v0.1.0` + опционально `imageRegistry` — [`charts/tdb-operator/values.yaml`](../charts/tdb-operator/values.yaml) | `push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8:v0.1.0` (`JOBS_IMAGE` в `product.go`) |
| **etcd** | `etcd.image.repository` / `tag` в [`charts/tarantooldb/values.yaml`](../charts/tarantooldb/values.yaml) (и остальные cluster charts) | matrix подставляет `__ETCD_REPO__` / `__ETCD_TAG__` в `etcd.image` |

Jobs image передаётся в operator Deployment как `--jobs-image` (chart `jobsImage`). TQE/TCS используют те же defaults в своих operator charts.

### Образы приложений

Для каждого продукта — **три способа** получить app image для тестов.

#### TDB и plain Tarantool (один образ)

Оба chart'а (`tarantooldb`, `tarantool-sample`) мапят `image.repository` / `image.tag` в CR Spec.

| Способ | Команда / путь | Итоговый тег |
|--------|----------------|--------------|
| **1. Chart default (kind)** | Собрать/загрузить образ с тегом из values | `tarantooldb:dev` — [`charts/tarantooldb/values.yaml`](../charts/tarantooldb/values.yaml) `image.repository` + `image.tag` |
| **2. Pull из GitLab** | `docker pull registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb:3.2.0` | Тот же путь, что `APP_IMAGE_REPOSITORY` + `APP_TAG` в [`test/matrix/harness/product.go`](../test/matrix/harness/product.go) |
| **3. Сборка из Customer Zone** | Tarball `tarantooldb-3.2.0.linux.x86_64.tar.gz` из Customer Zone → [`test/matrix/distro/build.sh`](../test/matrix/distro/build.sh) `tdb` + [`test/matrix/distro/Dockerfile.tdb`](../test/matrix/distro/Dockerfile.tdb) | Локальный тег `tarantooldb:3.2.0` (layout как в upstream [`tarantool/tdb/tarantooldb`](https://gitlab.corp.mail.ru/tarantool/tdb/tarantooldb) `Dockerfile`) |

Customer Zone (нужен логин): пакеты `for_deploy` — см. [`test/matrix/distro/README.md`](../test/matrix/distro/README.md) (`…/packages/tarantooldb/release/for_deploy/linux/x86_64/3.x/`).

Helm с corp image:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0 \
  --set image.pullPolicy=Always
```

#### TQE (Queue Enterprise)

| Способ | Команда / путь | Итоговый тег |
|--------|----------------|--------------|
| **1. Chart default (kind)** | `tarantool-queue:dev` | [`charts/tarantool-queue/values.yaml`](../charts/tarantool-queue/values.yaml) |
| **2. Pull из GitLab** | `docker pull registry-gitlab.corp.mail.ru/tarantool/cdc/v9/tarantool-cdc/message-queue-ee:v3.6.0` | `TQE_APP_IMAGE_REPOSITORY` в `product.go` — **не** `tarantool/tqe/message-queue` |
| **3. Wrap upstream** | [`test/matrix/distro/Dockerfile.tqe-wrap`](../test/matrix/distro/Dockerfile.tqe-wrap) `FROM registry-gitlab.corp.mail.ru/.../message-queue-ee:v3.6.0` | Matrix тег `v3.6.0-matrix` |
| **4. Сборка из Customer Zone** | `message-queue-ee-*.tar.gz` / `.rpm` → `build.sh tqe` | `tarantool-queue:<version>` |

Customer Zone: `…/packages/message-queue-ee/release/linux/x86_64/`. Upstream Dockerfile: GitLab `tarantool/tqe/message-queue`.

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-queue -n tqe-demo --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/cdc/v9/tarantool-cdc/message-queue-ee \
  --set image.tag=v3.6.0
```

#### TCS (Column Store)

| Способ | Команда / путь | Итоговый тег |
|--------|----------------|--------------|
| **1. Chart default (kind)** | `tarantool-columnstore:dev` | [`charts/tarantool-columnstore/values.yaml`](../charts/tarantool-columnstore/values.yaml) |
| **2. Pull из GitLab** | `docker pull registry-gitlab.corp.mail.ru/tarantool/tcs/tcs/tarantool_column_store:release-1.3.1` | `TCS_APP_IMAGE_REPOSITORY` + tag `release-1.3.1` в `product.go` |
| **3. Wrap upstream** | [`test/matrix/distro/Dockerfile.tcs-wrap`](../test/matrix/distro/Dockerfile.tcs-wrap) `FROM …/tarantool_column_store:release-1.3.1` | Matrix тег `1.3.1-matrix` (для arm64 smoke — `0.32.0-matrix`, см. комментарий в wrap) |
| **4. Сборка из Customer Zone** | `tarantool_column_store-*.tar.gz` → `build.sh tcs` | `tarantool-columnstore:<version>` |

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-columnstore -n tcs-demo --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tcs/tcs/tarantool_column_store \
  --set image.tag=release-1.3.1
```

### kind / minikube (локальный kubeconfig)

Если context указывает на kind — загрузите локальные теги **до** helm:

```bash
export KUBE_CONTEXT=kind-tdb
kubectl config use-context "$KUBE_CONTEXT"

kind load docker-image \
  tdb-operator:dev tarantooldb:dev etcd:3.5.15 \
  tqe-operator:dev tarantool-queue:dev \
  tcs-operator:dev tarantool-columnstore:dev \
  --name tdb
```

Или не грузите в kind, а укажите registry URL в helm (как в [§ Работа через kubeconfig](#работа-через-kubeconfig) п.3).

### Registry login (corp kube)

```bash
docker login registry-gitlab.corp.mail.ru
docker login push-stage-public-registry.infra.devmail.ru

helm --kube-context "$KUBE_CONTEXT" upgrade --install tdb-op ./charts/tdb-operator -n tdb-system --create-namespace \
  --set imageRegistry=push-stage-public-registry.infra.devmail.ru \
  --set jobsImage.repository=infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8 \
  --set jobsImage.tag=v0.1.0 \
  --set rbac.secretNamespaces[0]=tdb-demo
```

---

## Типичные overrides для тестов

### HA (2×2)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  -f - <<'EOF'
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
EOF
```

### StorageClass (нет default в кластере)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  --set storage.persistence.storageClassName=standard
```

### Backup (S3)

Предсоздайте Secret с ключами S3, затем overlay:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  -f charts/tarantooldb/examples/backup-box-only.yaml
```

Детали restore/S3 — [BACKUP_RESTORE.md](BACKUP_RESTORE.md).

### TLS (iproto)

Values во **всех** cluster charts (`tarantooldb`, `tarantool-sample`, `tarantool-queue`, `tarantool-columnstore`):

| Key | Default | Назначение |
|-----|---------|------------|
| `tls.enabled` | `false` | TLS на iproto listen/advertise |
| `tls.existingSecret` | `""` | BYO Secret; пусто + `enabled` → per-instance `{pod}-tls-certificate` |
| `tls.mountPath` | `/etc/tarantool/tls` | mount в pod (`ca.crt`, `tls.crt`, `tls.key`) |

Secret type `kubernetes.io/tls` или `generic` с ключами `ca.crt` (опционально), `tls.crt`, `tls.key`. Outbound TLS (S3/rclone) — отдельно `trustBundle.*` в values.

**BYO сертификат** (prod / ручной smoke):

```bash
kubectl --context "$KUBE_CONTEXT" -n tdb-demo create secret generic demo-tls-certificate \
  --from-file=ca.crt=ca.pem \
  --from-file=tls.crt=cert.pem \
  --from-file=tls.key=key.pem

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo \
  --create-namespace \
  --set tls.enabled=true \
  --set tls.existingSecret=demo-tls-certificate \
  --set tls.mountPath=/etc/tarantool/tls
```

**Self-signed для тестов** — matrix генерирует `demo-tls-certificate` через Helm fixtures ([`test/matrix/charts/fixtures/`](../test/matrix/charts/fixtures/)); overlay [`test/matrix/tdb/values/00-tls.yaml`](../test/matrix/tdb/values/00-tls.yaml) держит TLS включённым на каждом upgrade.

Проверка в pod (подставьте имя storage-pod из `kubectl get pods`):

```bash
POD=$(kubectl --context "$KUBE_CONTEXT" -n tdb-demo get pods -l app.kubernetes.io/component=storage \
  -o jsonpath='{.items[0].metadata.name}')
kubectl --context "$KUBE_CONTEXT" -n tdb-demo exec "$POD" -c tarantool -- ls -la /etc/tarantool/tls
```

Matrix TLS-сценарии: `make e2e-matrix-one PKG=tdb RUN=Test_TLS` (1×1), `RUN=Test_TLS_3x1` (1×3 HA).

### Полный набор фич (HA + backup + spaces)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  -f charts/tarantooldb/examples/full-features.yaml
```

### Break-glass (pause reconcile)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantooldb -n tdb-demo --create-namespace \
  --set annotations."tarantool.example.org/reconciliationLoop"=disabled
```

### Admission webhook (опционально)

По умолчанию webhook **выключен** (удобно для kind). Включение — values `webhook.enabled=true` в operator chart; для minikube может понадобиться `hostNetwork` + `webhook.url`. См. комментарии в `charts/tdb-operator/values.yaml`.

### Registry (удалённый kube)

Тот же набор values, что в [§ Работа через kubeconfig](#работа-через-kubeconfig) п.4 — operator/jobs из stage registry, app из GitLab.

---

## Operator RBAC (platform)

Operator charts используют library [`tarantool-base-operator`](../charts/tarantool-base-operator/): `rbac.create: true` (default) рендерит ClusterRole + Binding через helper `tarantool-base-operator.clusterRBAC` (pods, STS, jobs, product CRD API group).

| Chart | Дополнительно |
|-------|---------------|
| `tdb-operator` | namespaced Secret Roles в `rbac.secretNamespaces` (см. выше); флаг `--secret-namespaces` в Deployment |
| `tqe-operator`, `tcs-operator` | только ClusterRole; поле `secretNamespaces` в values зарезервировано (не используется) |

Cluster charts используют [`tarantool-base-app`](../charts/tarantool-base-app/): platform-аннотации на CR/Pods (`tarantool.example.org/*`) — lifecycle, metrics, jobs ServiceAccount.

---

## CRD и upgrade

CRD ставится из `files/crds/` через Helm templates (`crds.install: true`), чтобы **`helm upgrade` обновлял схему** (не install-only папка `crds/`).

После изменения API в репозитории:

```bash
make generate charts-sync-crd charts-lint
```

Adopt со старых релизов и out-of-band apply — [charts/README.md](../charts/README.md#crd-install--upgrade).

---

## Диагностика

Подставьте свой продукт (`tdb-demo` / `tqe-demo` / `tcs-demo`) и CR kind:

```bash
export KUBE_CONTEXT=…   # ваш context
NS=tdb-demo; KIND=tdbcluster; NAME=demo
kubectl --context "$KUBE_CONTEXT" -n "$NS" get "$KIND" -o wide
kubectl --context "$KUBE_CONTEXT" -n "$NS" describe "$KIND" "$NAME"
kubectl --context "$KUBE_CONTEXT" -n "$NS" get pods,job,cronjob,pvc
kubectl --context "$KUBE_CONTEXT" -n tdb-system logs deploy/tdb-operator-lifecycle -c manager --tail=200
```

| Сигнал | Где смотреть |
|--------|--------------|
| Phase / Ready / Step | `kubectl get tdbcluster`, printcolumns |
| Причина поломки | `status.failure.{reason,message,fix}` |
| Текущий шаг | `status.lastOperation` |
| Jobs | `*-config-publish-*`, `*-bootstrap-*`, `*-rebalance-*`, `*-backup-*`, `*-restore-*` |

Матрица reason → fix: [TROUBLESHOOTING.md](TROUBLESHOOTING.md).

### Metrics (TDB operator)

По умолчанию HTTPS `:8443` + RBAC; Service для scrape **выключен** (`metrics.service.enabled: false`). Port-forward:

```bash
kubectl --context "$KUBE_CONTEXT" -n tdb-system port-forward deploy/tdb-operator-lifecycle 8443:8443 &
TOKEN=$(kubectl --context "$KUBE_CONTEXT" -n tdb-system create token tarantooldb-operator-controller-manager)
curl -sk -H "Authorization: Bearer $TOKEN" https://127.0.0.1:8443/metrics | head
```

Или включите Service в operator chart (`metrics.service.enabled: true`) и бейте в `https://tdb-operator-metrics.tdb-system.svc:8443/metrics`.

TQE/TCS operators по умолчанию `:8080` без auth (`metrics.secure: false` в их values).

---

## Автоматизированная matrix

Полный data-survival contour (backup/restore/scale/TLS/…) — **не CI**, только локально. Кейсы **`t.Parallel()`-safe**: каждый тест в своём NS, cleanup в конце.

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=docker-desktop    # или kind-tdb, team-stage-01, …
export USE_LOCAL_OPERATOR=1           # опционально: собрать operator локально

make e2e-matrix                                    # tdb + tnt + tqe + tcs
make e2e-matrix-one PKG=tdb RUN=Test_1x1
make e2e-matrix-one PKG=tnt RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
make e2e-matrix-one PKG=tdb RUN=Test_TLS
make e2e-matrix-one PKG=tdb RUN=Test_TLS_3x1
make e2e-matrix-one PKG=tqe RUN=Test_TLS_3x1
make e2e-matrix-one PKG=tcs RUN=Test_FullLifecycle
```

| PKG | Operator | Cluster chart | CR Kind |
|-----|----------|---------------|---------|
| `tdb` | `tdb-operator` | `tarantooldb` | `TdbCluster` |
| `tnt` | `tdb-operator` (shared) | `tarantool-sample` | `TdbCluster` |
| `tqe` | `tqe-operator` | `tarantool-queue` | `TqeCluster` |
| `tcs` | `tcs-operator` | `tarantool-columnstore` | `TcsCluster` |

TDB/TNT делят один `tdb-operator`; harness обновляет `rbac.secretNamespaces` под mutex по мере регистрации NS кейсов ([`test/matrix/harness/setup.go`](../test/matrix/harness/setup.go)).

### Сценарии по продуктам

| Test | TDB | TNT | TQE | TCS |
|------|-----|-----|-----|-----|
| `Test_1x1` | fresh 1×1 | ✓ | ✓ | ✓ |
| `Test_1x3` | 1×3 topology | ✓ | ✓ | ✓ |
| `Test_Scale` | 1×1 → 2×2 → 3×2 | 1×1 → 2×2 | 1×1 → 2×2 | 1×1 → 2×2 |
| `Test_Backup` | box 1×1 | ✓ | ✓ | ✓ |
| `Test_Restore` | seed → backup → restore NS | ✓ | ✓ | ✓ |
| `Test_TLS` | TLS-born 1×1 | ✓ | ✓ | ✓ |
| `Test_TLS_3x1` | TLS-born 1×3 | — | ✓ | — |
| `Test_PVCReplace` | 1×3 + pvc-replace | ✓ | ✓ | ✓ |
| `Test_PodRecovery` | 1×3 chaos RO/RW | ✓ | ✓ | RO only (manual failover) |
| `Test_FullLifecycle` | HA/scale/pause/config/… | 1×1 → 2×2 | + gRPC | + scheduler |

Env overrides образов: `APP_*`, `TNT_APP_*`, `TQE_APP_*`, `TCS_APP_*` — см. [`test/matrix/harness/product.go`](../test/matrix/harness/product.go).

См. [test/matrix/README.md](../test/matrix/README.md).

---

## Проверка инструкции

Что можно проверить **без живого кластера** (CI / локально):

```bash
make charts-lint              # helm lint + template всех 7 charts + CRD install flag
./scripts/verify-cookbook.sh  # пути examples, имена Deployment, product.go image paths
```

Что проверяет **реальный kube** (ручной contour, не в CI):

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=…
export USE_LOCAL_OPERATOR=1     # собрать operator из репо
make e2e-matrix-one PKG=tdb RUN=Test_1x1
make e2e-matrix-one PKG=tqe RUN=Test_1x1
make e2e-matrix-one PKG=tcs RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_TLS_3x1   # TLS + HA
make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
```

**VKCS stand** (bastion + dp-repo + taint `standalone`): полный smoke всех 4 продуктов одной командой — [STAND.md](STAND.md) (`bash scripts/stand-test-all.sh`).

| Уровень | Что доказывает |
|---------|----------------|
| `charts-lint` | Helm charts рендерятся, CRD в templates |
| `verify-cookbook` | COOKBOOK ссылается на существующие файлы; `deploy/tdb-operator-lifecycle` |
| `e2e-matrix` | pull образов + helm install + Ready + scale/backup/TLS/… |

`kubectl wait --for=condition=Ready tdbcluster/…` работает, когда operator выставил condition `Ready` в status (может занять 10–20 мин на первом старте).

---

## Index: values и examples

| Path | Назначение |
|------|------------|
| `charts/tdb-operator/values.yaml` | TDB/plain operator |
| `charts/tqe-operator/values.yaml` | TQE operator |
| `charts/tcs-operator/values.yaml` | TCS operator |
| `charts/tarantooldb/values.yaml` | TdbCluster CR reference |
| `charts/tarantool-sample/values.yaml` | plain Tarantool CR reference |
| `charts/tarantool-queue/values.yaml` | TQE CR reference |
| `charts/tarantool-columnstore/values.yaml` | TCS CR reference |
| `charts/tarantooldb/examples/backup-box-only.yaml` | S3 + box CronJob |
| `charts/tarantooldb/examples/full-features.yaml` | HA + backup + spaces |
| `charts/tarantool-sample/examples/*` | то же для plain Tarantool |
| `charts/tarantool-queue/examples/grpc.yaml` | gRPC addons |
| `charts/tarantool-columnstore/examples/scheduler.yaml` | scheduler addon |

---

## Related

- [charts/README.md](../charts/README.md) — library charts, CRD adopt
- [test/matrix/distro/README.md](../test/matrix/distro/README.md) — сборка app images из Customer Zone tar.gz/rpm
- [test/matrix/README.md](../test/matrix/README.md) — matrix e2e, env overrides (`APP_*`, `TQE_APP_*`, `TCS_APP_*`)
- [USE_CASES.md](USE_CASES.md) — capabilities
- [OPERATOR.md](OPERATOR.md) — Ready, scale-down, upgrade
- [BACKUP_RESTORE.md](BACKUP_RESTORE.md)
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md)
