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
| `make verify-crd` | CRD bundle ↔ `config/crd/bases` |

**Локально перед тегом:** `make charts-lint` (Helm lint + CE overlay template gate).

GitLab CI: `lint:go`, `test:go` (см. [`.gitlab-ci.yml`](../.gitlab-ci.yml)). Helm/charts в CI не проверяются.

---

## Matrix e2e (ручной, блокер релиза)

E2E **не в CI** — [`test/matrix/README.md`](../test/matrix/README.md).

Перед тегом:

```bash
export KUBE_CONTEXT=… USE_LOCAL_OPERATOR=1
make e2e-matrix   # tdb + tnt
```

Matrix waits on product cluster CR kinds: `TarantoolCluster`.

---

## CE smoke: file config delivery

Helm overlay с file delivery:

```bash
helm upgrade --install demo ./charts/tarantool-cluster -n tarantool-demo \
  --create-namespace -f charts/tarantool-cluster/examples/ce.yaml
kubectl -n tarantool-demo wait --for=condition=Ready tarantoolcluster/demo --timeout=20m
```

Проверки в `make charts-lint`:

- рендерится `TarantoolCluster` + group CRs;
- `configDelivery.type: file`.

Оператор: `charts/tarantool-operator` → `cmd/manager`; webhook отклоняет `configDelivery.type` кроме `file` на `TtCluster`.

---

## Связанные документы

| Документ | Роль |
|----------|------|
| [ADR_CE_ONLY.md](ADR_CE_ONLY.md) | CE-only scope |
| [ARCHITECTURE.md](ARCHITECTURE.md) | multi-CR layers L0–L13 |
