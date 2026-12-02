# Release gate

Критерии релиза перед тегом — автоматические проверки + ручной matrix smoke.

**Автоматизация (локально перед тегом):**

```bash
make release-gate          # полный набор (generate, vet, test, glint, charts-lint, verify-*)
make release-gate-ce-smoke # только Helm CE overlay
```

Скрипт: [`scripts/verify-release-gate.sh`](../scripts/verify-release-gate.sh).

---

## CI green (обязательно)

| Команда | Что проверяет |
|---------|----------------|
| `make generate` | CRD / deepcopy / manifests синхронны |
| `make vet` | go vet |
| `make test` | unit + integration в репозитории |
| `make glint` | readability / style gate |
| `make archlint` | repo layer boundaries (`operators/*` → `pkg/sdk`; bridge islands) |
| `make verify-product-imports` | TDB/TQE/TCS do not import each other's packages |
| `make verify-crd` | CRD bundle ↔ `config/crd/bases` |
| `make verify-platform-labels` | platform label contract |

**Локально перед тегом:** `make charts-lint` (Helm lint + CE overlay template gate).

GitLab CI: `lint:go`, `test:go` (см. [`.gitlab-ci.yml`](../.gitlab-ci.yml)). Helm/charts в CI не проверяются.

---

## Matrix e2e (ручной, блокер релиза)

E2E **не в CI** — [`test/matrix/README.md`](../test/matrix/README.md).

Перед тегом:

```bash
export KUBE_CONTEXT=… USE_LOCAL_OPERATOR=1
make e2e-matrix   # tdb + tnt + tqe + tcs
```

Matrix waits on product cluster CR kinds: `TdbCluster`, `TqeCluster`, `TcsCluster`.

---

## CE smoke: file config delivery

Helm overlay без managed etcd:

```bash
helm upgrade --install demo ./charts/tarantooldb -n tdb-demo \
  --create-namespace -f charts/tarantooldb/examples/ce.yaml
kubectl -n tdb-demo wait --for=condition=Ready tdbcluster/demo --timeout=20m
```

Проверки в `make charts-lint`:

- рендерится `TdbCluster` + group CRs;
- `configDelivery.type: file`.

Operator CE: `charts/tdb-operator` `edition: ce` → `cmd/manager-ce`; webhook отклоняет `configDelivery: etcd|tarantool` на `TdbCluster` / `TtCluster`.

---

## EE smoke (ручной)

```bash
# chart edition: ee, configDelivery.type: etcd (или tarantool)
helm upgrade --install demo ./charts/tarantooldb -n tdb-demo \
  --create-namespace -f charts/tarantooldb/examples/ee.yaml   # when added
kubectl -n tdb-demo get tdbcluster,ttcluster,pods
```

Сценарий: managed etcd pods → publish в storage → drift watch → optional integrity (`configStorage.integrity`).

См. [ADR_CE_EE_LAYERS.md](ADR_CE_EE_LAYERS.md) § Release gate.

---

## Связанные документы

| Документ | Роль |
|----------|------|
| [ADR_CE_EE_LAYERS.md](ADR_CE_EE_LAYERS.md) | CE/EE gates |
| [ARCHITECTURE.md](ARCHITECTURE.md) | multi-CR layers L0–L13 |
