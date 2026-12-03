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
helm lint ./charts/tarantool-operator ./charts/tarantool-cluster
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

export OP_NS=tarantool-system          # operator namespace
export APP_NS=tarantool-demo           # cluster CR namespace
export OP_RELEASE=tarantool-op
export APP_RELEASE=demo
```

**TDB** — operator, затем cluster:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install "$OP_RELEASE" ./charts/tarantool-operator \
  -n "$OP_NS" --create-namespace --wait --timeout 3m \
  --set "rbac.secretNamespaces[0]=${APP_NS}" \
  --set imageRegistry=push-stage-public-registry.infra.devmail.ru \
  --set image.repository=infra/paas/data-platform/data-images/tarantool-operator-0.1.0-redos8 \
  --set image.tag=v0.1.0 \
  --set jobsImage.repository=infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8 \
  --set jobsImage.tag=v0.1.0

helm --kube-context "$KUBE_CONTEXT" upgrade --install "$APP_RELEASE" ./charts/tarantool-cluster \
  -n "$APP_NS" --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0 \
  --set storage.persistence.storageClassName=standard    # если нет default SC

kubectl --context "$KUBE_CONTEXT" -n "$APP_NS" wait --for=condition=Ready tarantoolcluster/"$APP_RELEASE" --timeout=20m
kubectl --context "$KUBE_CONTEXT" -n "$APP_NS" get tarantoolcluster,pods,pvc
```

Скрипт-обёртка (использует **текущий** context из kubeconfig — перед запуском сделайте `kubectl config use-context`):

```bash
export KUBECONFIG=~/.kube/config
kubectl config use-context "$KUBE_CONTEXT"
OP_NS=tarantool-system APP_NS=tarantool-demo ./scripts/charts-kind-install.sh \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0
```

### 5. Несколько кластеров / продуктов

Один kubeconfig-файл — разные context'ы:

```bash
# stage TDB
export KUBE_CONTEXT=stage-west
kubectl config use-context "$KUBE_CONTEXT"
helm --kube-context "$KUBE_CONTEXT" upgrade --install tarantool-op ./charts/tarantool-operator -n tarantool-system --create-namespace …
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
| [`charts/tarantool-operator`](../charts/tarantool-operator/) | CRD + lifecycle Deployment + RBAC (**TDB** и plain Tarantool) |
| [`charts/tarantool-cluster`](../charts/tarantool-cluster/) | `TarantoolCluster` + group CRs (роли CRUD/dictionary) |
| [`charts/tarantool-cluster`](../charts/tarantool-cluster/) | тот же Kind, defaults plain Tarantool (`/tnt`, пустые roles) |

Библиотеки `tarantool-base-operator` / `tarantool-base-app` отдельно не ставятся — подтягиваются как Helm dependencies.

Порядок всегда один: **operator chart → cluster chart** в namespace приложения.

---

## Все приложения

В репозитории одна продуктовая линейка (TDB и plain Tarantool). Она использует общий **SDK** (`pkg/sdk/pipeline`): workloads, config publish, backup, recovery. Продуктовая логика — в `operators/tarantool` (hooks, addons, CRD).

| Продукт | CR Kind | Operator chart | Cluster chart | Manager binary |
|---------|---------|----------------|---------------|----------------|
| **TarantoolDB** | `TarantoolCluster` | `tarantool-operator` | `tarantooldb` | `cmd/manager` (`tarantool-operator`) |
| **Plain Tarantool** | `TarantoolCluster` (тот же) | `tarantool-operator` | `tarantool-sample` | тот же |

TDB и plain Tarantool — **один operator**, различаются chart defaults (roles).

### TarantoolDB

Коммерческий Tarantool DB: vshard, CRUD/dictionary roles, spaces, external replication.

| | |
|--|--|
| Topology | storage shards × RF + router |
| Роли в config | `roles.crud-*`, `dictionary.*`, `app.vshard_bootstrapper` (defaults chart) |
| Product addons | spaces Job, external replication status |
| App image | см. [§ Образы приложений](#образы-приложений) → TDB / plain Tarantool |

```bash
# Минимальный пример — только с kind load или своими образами в registry; иначе см. § kubeconfig п.4
helm --kube-context "$KUBE_CONTEXT" upgrade --install tarantool-op ./charts/tarantool-operator \
  -n tarantool-system --create-namespace \
  --set rbac.secretNamespaces[0]=tarantool-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace

kubectl --context "$KUBE_CONTEXT" -n tarantool-demo wait --for=condition=Ready tarantoolcluster/demo --timeout=15m
```

CE file config overlay:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo \
  --create-namespace -f charts/tarantool-cluster/examples/ce.yaml

kubectl --context "$KUBE_CONTEXT" -n tarantool-demo wait --for=condition=Ready tarantoolcluster/demo --timeout=20m
kubectl --context "$KUBE_CONTEXT" -n tarantool-demo get tarantoolcluster,tarantoolstorage,tarantoolrouters,pods
```

Release criteria: [RELEASE_GATE.md](RELEASE_GATE.md).

`rbac.secretNamespaces` — **обязателен**, когда CR живёт **не** в NS operator'а: lifecycle читает `{name}-client-password` в NS кластера. Пустой список → Role только в NS релиза operator chart (single-ns install). Helper `tarantool-operator.secretNamespaces` подставляет release NS, если список пуст — см. [`charts/tarantool-operator/templates/_helpers.tpl`](../charts/tarantool-operator/templates/_helpers.tpl).

Runtime knobs (log/memtx/wal/…) — только `config.global` в values/CR; secrets и topology keys в overlay отклоняются webhook'ом. Невалидный assembled config → `InvalidConfig` в status до publish.

### Plain Tarantool (`tarantool-sample`)

Тот же CR `TarantoolCluster` и тот же `tarantool-operator`, но без продуктовых ролей TDB:

| | TDB | plain TNT |
|--|--|--|
| Отличия от TDB | product roles в `config.groups` | пустые roles |
| Topology SSOT | `config.groups.*.replicasets/instances` | то же |
| Group CR sync | `TarantoolCluster` → `TarantoolStorage`/`TarantoolRouters` | то же |

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install tarantool-op ./charts/tarantool-operator \
  -n tarantool-system --create-namespace \
  --set rbac.secretNamespaces[0]=tnt-demo

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tnt-demo --create-namespace

kubectl --context "$KUBE_CONTEXT" -n tnt-demo wait --for=condition=Ready tarantoolcluster/demo --timeout=15m
```

### Общее для всех приложений

| Компонент | Поведение |
|-----------|-----------|
| Jobs image | `tt` + `rclone` + `kubectl` — bootstrap, publish, backup, restore |
| Credentials | chart создаёт Secret с паролем (`clientPasswordSecret.create: true`); plaintext в values **нельзя** |
| PVC | `storage.persistence.storageClassName` — если в кластере нет default StorageClass |
| Webhook | по умолчанию **выключен** (удобно для kind) |
| Backup | full-only (`boxBackup` / `spec.backup`); см. [BACKUP_RESTORE.md](BACKUP_RESTORE.md) |

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=my-cluster
kubectl config use-context "$KUBE_CONTEXT"
./scripts/charts-kind-install.sh
```

---

## Образы

Три слоя: **operator** (этот репозиторий), **app** (продукт Tarantool), **platform** (jobs). Ниже — откуда каждый берётся в коде.

### Operator images (этот репозиторий)

Собираются из корневого [`Dockerfile`](../Dockerfile) (base: `stage-registry.infra.devmail.ru/external/redos:8.0c`, builder: `…/go-builder:1.25-redos8`). CI пушит в `$DOCKER_STAGE_PUBLIC/$CI_PROJECT_PATH` — см. [`.gitlab-ci.yml`](../.gitlab-ci.yml).

| Продукт | Локальная сборка | Бинарь в образе | Chart `image.repository:tag` |
|---------|------------------|-----------------|------------------------------|
| TDB / plain Tarantool | `docker build -t tarantool-operator:dev .` | `/manager`, `/tarantool-im` | `tarantool-operator:dev` — [`charts/tarantool-operator/values.yaml`](../charts/tarantool-operator/values.yaml) |

Matrix e2e (corp registry, если не `USE_LOCAL_OPERATOR=1`):

```text
push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tarantool-operator-0.1.0-redos8:v0.1.0
```

Источник env-defaults: [`test/matrix/harness/product.go`](../test/matrix/harness/product.go) (`OPERATOR_REPO`).

### Platform images (jobs)

| Компонент | Chart default (kind) | Откуда в corp / matrix |
|-----------|----------------------|-------------------------|
| **Jobs** (`tt` + `rclone` + `kubectl`) | `jobsImage.repository: infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8`, `tag: v0.1.0` + опционально `imageRegistry` — [`charts/tarantool-operator/values.yaml`](../charts/tarantool-operator/values.yaml) | `push-stage-public-registry.infra.devmail.ru/infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8:v0.1.0` (`JOBS_IMAGE` в `product.go`) |

Jobs image передаётся в operator Deployment как `--jobs-image` (chart `jobsImage`).

### Образы приложений

Для каждого продукта — **три способа** получить app image для тестов.

#### TDB и plain Tarantool (один образ)

Оба chart'а (`tarantooldb`, `tarantool-sample`) мапят `image.repository` / `image.tag` в CR Spec.

| Способ | Команда / путь | Итоговый тег |
|--------|----------------|--------------|
| **1. Chart default (kind)** | Собрать/загрузить образ с тегом из values | `tarantool-app:dev` — [`charts/tarantool-cluster/values.yaml`](../charts/tarantool-cluster/values.yaml) `image.repository` + `image.tag` |
| **2. Pull из GitLab** | `docker pull registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb:3.2.0` | Тот же путь, что `APP_IMAGE_REPOSITORY` + `APP_TAG` в [`test/matrix/harness/product.go`](../test/matrix/harness/product.go) |
| **3. Сборка из Customer Zone** | Tarball `tarantooldb-3.2.0.linux.x86_64.tar.gz` из Customer Zone → [`test/matrix/distro/build.sh`](../test/matrix/distro/build.sh) `tdb` + [`test/matrix/distro/Dockerfile.tdb`](../test/matrix/distro/Dockerfile.tdb) | Локальный тег `tarantooldb:3.2.0` (layout как в upstream [`tarantool/tdb/tarantooldb`](https://gitlab.corp.mail.ru/tarantool/tdb/tarantooldb) `Dockerfile`) |

Customer Zone (нужен логин): пакеты `for_deploy` — см. [`test/matrix/distro/README.md`](../test/matrix/distro/README.md) (`…/packages/tarantooldb/release/for_deploy/linux/x86_64/3.x/`).

Helm с corp image:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
  --set image.repository=registry-gitlab.corp.mail.ru/tarantool/tdb/tarantooldb/tarantooldb \
  --set image.tag=3.2.0 \
  --set image.pullPolicy=Always
```

### kind / minikube (локальный kubeconfig)

Если context указывает на kind — загрузите локальные теги **до** helm:

```bash
export KUBE_CONTEXT=kind-tdb
kubectl config use-context "$KUBE_CONTEXT"

kind load docker-image \
  tarantool-operator:dev tarantool-app:dev \
  --name tdb
```

Или не грузите в kind, а укажите registry URL в helm (как в [§ Работа через kubeconfig](#работа-через-kubeconfig) п.3).

### Registry login (corp kube)

```bash
docker login registry-gitlab.corp.mail.ru
docker login push-stage-public-registry.infra.devmail.ru

helm --kube-context "$KUBE_CONTEXT" upgrade --install tarantool-op ./charts/tarantool-operator -n tarantool-system --create-namespace \
  --set imageRegistry=push-stage-public-registry.infra.devmail.ru \
  --set jobsImage.repository=infra/paas/data-platform/data-images/tarantool-tt-2.14.0-redos8 \
  --set jobsImage.tag=v0.1.0 \
  --set rbac.secretNamespaces[0]=tarantool-demo
```

---

## Типичные overrides для тестов

### HA (2×2)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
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
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
  --set storage.persistence.storageClassName=standard
```

### Backup (S3)

Предсоздайте Secret с ключами S3, затем overlay:

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
  -f charts/tarantool-cluster/examples/backup-box-only.yaml
```

Детали restore/S3 — [BACKUP_RESTORE.md](BACKUP_RESTORE.md).

### TLS (iproto)

Values во **всех** cluster charts (`tarantooldb`, `tarantool-sample`):

| Key | Default | Назначение |
|-----|---------|------------|
| `tls.enabled` | `false` | TLS на iproto listen/advertise |
| `tls.existingSecret` | `""` | BYO Secret; пусто + `enabled` → per-instance `{pod}-tls-certificate` |
| `tls.mountPath` | `/etc/tarantool/tls` | mount в pod (`ca.crt`, `tls.crt`, `tls.key`) |

Secret type `kubernetes.io/tls` или `generic` с ключами `ca.crt` (опционально), `tls.crt`, `tls.key`. Outbound TLS (S3/rclone) — отдельно `trustBundle.*` в values.

**BYO сертификат** (prod / ручной smoke):

```bash
kubectl --context "$KUBE_CONTEXT" -n tarantool-demo create secret generic demo-tls-certificate \
  --from-file=ca.crt=ca.pem \
  --from-file=tls.crt=cert.pem \
  --from-file=tls.key=key.pem

helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo \
  --create-namespace \
  --set tls.enabled=true \
  --set tls.existingSecret=demo-tls-certificate \
  --set tls.mountPath=/etc/tarantool/tls
```

**Self-signed для тестов** — matrix генерирует `demo-tls-certificate` через Helm fixtures ([`test/matrix/charts/fixtures/`](../test/matrix/charts/fixtures/)); overlay [`test/matrix/tdb/values/00-tls.yaml`](../test/matrix/tdb/values/00-tls.yaml) держит TLS включённым на каждом upgrade.

Проверка в pod (подставьте имя storage-pod из `kubectl get pods`):

```bash
POD=$(kubectl --context "$KUBE_CONTEXT" -n tarantool-demo get pods -l app.kubernetes.io/component=storage \
  -o jsonpath='{.items[0].metadata.name}')
kubectl --context "$KUBE_CONTEXT" -n tarantool-demo exec "$POD" -c tarantool -- ls -la /etc/tarantool/tls
```

Matrix TLS-сценарии: `make e2e-matrix-one PKG=tdb RUN=Test_TLS` (1×1), `RUN=Test_TLS_3x1` (1×3 HA).

### Полный набор фич (HA + backup + spaces)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
  -f charts/tarantool-cluster/examples/full-features.yaml
```

### Break-glass (pause reconcile)

```bash
helm --kube-context "$KUBE_CONTEXT" upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo --create-namespace \
  --set annotations."tarantool.example.org/reconciliationLoop"=disabled
```

### Admission webhook (опционально)

По умолчанию webhook **выключен** (удобно для kind). Включение — values `webhook.enabled=true` в operator chart; для minikube может понадобиться `hostNetwork` + `webhook.url`. См. комментарии в `charts/tarantool-operator/values.yaml`.

### Registry (удалённый kube)

Тот же набор values, что в [§ Работа через kubeconfig](#работа-через-kubeconfig) п.4 — operator/jobs из stage registry, app из GitLab.

---

## Operator RBAC (platform)

Operator charts используют library [`tarantool-base-operator`](../charts/tarantool-base-operator/): `rbac.create: true` (default) рендерит ClusterRole + Binding через helper `tarantool-operator.base.clusterRBAC` (pods, STS, jobs, product CRD API group).

| Chart | Дополнительно |
|-------|---------------|
| `tarantool-operator` | namespaced Secret Roles в `rbac.secretNamespaces` (см. выше); флаг `--secret-namespaces` в Deployment |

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

Подставьте свой продукт (`tarantool-demo`) и CR kind:

```bash
export KUBE_CONTEXT=…   # ваш context
NS=tarantool-demo; KIND=tarantoolcluster; NAME=demo
kubectl --context "$KUBE_CONTEXT" -n "$NS" get "$KIND" -o wide
kubectl --context "$KUBE_CONTEXT" -n "$NS" describe "$KIND" "$NAME"
kubectl --context "$KUBE_CONTEXT" -n "$NS" get pods,job,cronjob,pvc
kubectl --context "$KUBE_CONTEXT" -n tarantool-system logs deploy/tarantool-operator-lifecycle -c manager --tail=200
```

| Сигнал | Где смотреть |
|--------|--------------|
| Phase / Ready / Step | `kubectl get tarantoolcluster`, printcolumns |
| Причина поломки | `status.failure.{reason,message,fix}` |
| Текущий шаг | `status.lastOperation` |
| Jobs | `*-config-publish-*`, `*-bootstrap-*`, `*-rebalance-*`, `*-backup-*`, `*-restore-*` |

Матрица reason → fix: [TROUBLESHOOTING.md](TROUBLESHOOTING.md).

### Metrics (TDB operator)

По умолчанию HTTPS `:8443` + RBAC; Service для scrape **выключен** (`metrics.service.enabled: false`). Port-forward:

```bash
kubectl --context "$KUBE_CONTEXT" -n tarantool-system port-forward deploy/tarantool-operator-lifecycle 8443:8443 &
TOKEN=$(kubectl --context "$KUBE_CONTEXT" -n tarantool-system create token tarantool-operator-controller-manager)
curl -sk -H "Authorization: Bearer $TOKEN" https://127.0.0.1:8443/metrics | head
```

Или включите Service в operator chart (`metrics.service.enabled: true`) и бейте в `https://tarantool-operator-metrics.tarantool-system.svc:8443/metrics`.

---

## Автоматизированная matrix

Полный data-survival contour (backup/restore/scale/TLS/…) — **не CI**, только локально. Кейсы **`t.Parallel()`-safe**: каждый тест в своём NS, cleanup в конце.

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=docker-desktop    # или kind-tdb, team-stage-01, …
export USE_LOCAL_OPERATOR=1           # опционально: собрать operator локально

make e2e-matrix                                    # tdb + tnt
make e2e-matrix-one PKG=tdb RUN=Test_1x1
make e2e-matrix-one PKG=tnt RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
make e2e-matrix-one PKG=tdb RUN=Test_TLS
make e2e-matrix-one PKG=tdb RUN=Test_TLS_3x1
```

| PKG | Operator | Cluster chart | CR Kind |
|-----|----------|---------------|---------|
| `tdb` | `tarantool-operator` | `tarantooldb` | `TarantoolCluster` |
| `tnt` | `tarantool-operator` (shared) | `tarantool-sample` | `TarantoolCluster` |

TDB/TNT делят один `tarantool-operator`; harness обновляет `rbac.secretNamespaces` под mutex по мере регистрации NS кейсов ([`test/matrix/harness/setup.go`](../test/matrix/harness/setup.go)).

### Сценарии по продуктам

| Test | TDB | TNT |
|------|-----|-----|
| `Test_1x1` | fresh 1×1 | ✓ |
| `Test_1x3` | 1×3 topology | ✓ |
| `Test_Scale` | 1×1 → 2×2 → 3×2 | 1×1 → 2×2 |
| `Test_Backup` | box 1×1 | ✓ |
| `Test_Restore` | seed → backup → restore NS | ✓ |
| `Test_TLS` | TLS-born 1×1 | ✓ |
| `Test_TLS_3x1` | TLS-born 1×3 | — |
| `Test_PVCReplace` | 1×3 + pvc-replace | ✓ |
| `Test_PodRecovery` | 1×3 chaos RO/RW | ✓ |
| `Test_FullLifecycle` | HA/scale/pause/config/… | 1×1 → 2×2 |

Env overrides образов: `APP_*`, `TNT_APP_*` — см. [`test/matrix/harness/product.go`](../test/matrix/harness/product.go).

См. [test/matrix/README.md](../test/matrix/README.md).

---

## Проверка инструкции

Что можно проверить **без живого кластера** (CI / локально):

```bash
make charts-lint              # helm lint + template всех charts + CRD install flag
./scripts/verify-cookbook.sh  # пути examples, имена Deployment, product.go image paths
```

Что проверяет **реальный kube** (ручной contour, не в CI):

```bash
export KUBECONFIG=~/.kube/config
export KUBE_CONTEXT=…
export USE_LOCAL_OPERATOR=1     # собрать operator из репо
make e2e-matrix-one PKG=tdb RUN=Test_1x1
make e2e-matrix-one PKG=tdb RUN=Test_TLS_3x1   # TLS + HA
make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
```

**VKCS stand** (bastion + dp-repo + taint `standalone`): полный smoke одной командой — [STAND.md](STAND.md) (`bash scripts/stand-test-all.sh`).

| Уровень | Что доказывает |
|---------|----------------|
| `charts-lint` | Helm charts рендерятся, CRD в templates |
| `verify-cookbook` | COOKBOOK ссылается на существующие файлы; `deploy/tarantool-operator-lifecycle` |
| `e2e-matrix` | pull образов + helm install + Ready + scale/backup/TLS/… |

`kubectl wait --for=condition=Ready tarantoolcluster/…` работает, когда operator выставил condition `Ready` в status (может занять 10–20 мин на первом старте).

---

## Index: values и examples

| Path | Назначение |
|------|------------|
| `charts/tarantool-operator/values.yaml` | TDB/plain operator |
| `charts/tarantool-cluster/values.yaml` | TarantoolCluster CR reference |
| `charts/tarantool-cluster/values.yaml` | plain Tarantool CR reference |
| `charts/tarantool-cluster/examples/backup-box-only.yaml` | S3 + box CronJob |
| `charts/tarantool-cluster/examples/full-features.yaml` | HA + backup + spaces |
| `charts/tarantool-cluster/examples/*` | то же для plain Tarantool |

---

## Related

- [charts/README.md](../charts/README.md) — library charts, CRD adopt
- [test/matrix/distro/README.md](../test/matrix/distro/README.md) — сборка app images из Customer Zone tar.gz/rpm
- [test/matrix/README.md](../test/matrix/README.md) — matrix e2e, env overrides (`APP_*`)
- [USE_CASES.md](USE_CASES.md) — capabilities
- [OPERATOR.md](OPERATOR.md) — Ready, scale-down, upgrade
- [BACKUP_RESTORE.md](BACKUP_RESTORE.md)
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md)
