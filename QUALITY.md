# Quality contour for TarantoolDB lifecycle operator

Inspired by [agent quality curve / glint](https://habr.com/ru/articles/1068920/):
quality is a property of the verification loop, not of who wrote the line.

## Contour (must stay green)

```bash
# from repo root (tarantool-operator)
make check              # generate + vet + test + glint + lint + verify-crd
make vulncheck          # govulncheck ./... (stdlib + deps CVE graph)
make glint-readability  # advisory: glint -s medium (debt scan)
make cover              # ./operators/tdb/... + ./pkg/sdk/... ≥95%
make e2e                # fake-client operator contracts
```

| Gate | What it catches |
|------|-----------------|
| `go vet` / `golangci-lint` | Correctness, **context propagation**, security patterns (`gosec`), complexity/DRY — prod + tests |
| `govulncheck` (`make vulncheck`) | **CVE / stdlib exposure** along real import traces (not in `make check` until toolchain ≥ fixed Go) |
| `glint` (high+) | Agent-typical + **duplicates** + long/complex funcs; **includes `*_test.go`** |
| Unit tests | Domain invariants (Ready vs UnusablePVC/Rebalancing), topology, FSM |
| `pkg/sdk/k8scheck` | Pre-Create checks for Pod/PVC/Service/Job (toleration `Equal`/`Exists`, PVC `storageClassName`, names) — fake client skips apiserver admission |
| `make e2e` | Cross-package contracts: cutover, upgrade, Forbid, spaces, backup, restore, TQE/TCS pipeline addons |
| `make verify-crd` | Generated CRD committed; optional packaged CRD identity + status keys vs Go |

## Layout under test

After SDK split, domain code lives in:

| Path | Role |
|------|------|
| `operators/tdb/` | TDB product: adapt, controller, addons (spaces/extrepl), webhook |
| `operators/tqe/`, `operators/tcs/` | Thin products on shared pipeline (parity glint debt: cross-file duplicates) |
| `pkg/sdk/` | Kind-free platform: workload, config, backup, lifecycle, pipeline, k8scheck, … |
| `cmd/manager`, `cmd/tqe-manager`, `cmd/tcs-manager` | Process entrypoints (soft-excluded from cover bar) |

Legacy `internal/` is removed; do not reintroduce parallel copies.

## Additional quality criteria → linters

| Criterion | Meaning | Ready-made tooling | How we gate |
|-----------|---------|--------------------|-------------|
| **Readability** | Короткие функции, мало вложенности, низкая cyclomatic | **glint** `long-function` / `deep-nesting` / `cyclomatic-complexity`; **golangci** `funlen` / `nestif` / `gocyclo` | CI: thresholds in `.glint.yaml` + `.golangci.yml`. Debt: `make glint-readability` |
| **No duplicates (DRY)** | Нет copy-paste блоков / магических строк | **glint** `duplicate-block` / `cross-file-duplicate`; **golangci** `dupl` / `goconst`; glint `reimplemented-stdlib` | CI (high for cross-file; dupl threshold 80) |
| **Clarity (понятность кода)** | Имена, пустые блоки, shadowing, error masking | **glint** `naming-convention` / `shadow-variable` / `empty-block` / `error-masking` / `log-and-return-zero`; **golangci** `revive` (subset) | CI high+; revive на prod code |
| **Failure clarity** | On-call/portal: Reason + Fix без чтения Go | Не статический «стиль», а **API + tests** (`status.failure`, `fixCatalog`, `TestFixCatalog_*`) + [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | Tests + review contract |
| **Coverage** | Доменные пакеты покрыты | `go test -cover` / `make cover` | ≥95% `./operators/tdb/...` + `./pkg/sdk/...` |

### Готовые решения (что использовать, а не изобретать)

1. **[glint](https://github.com/aiseeq/glint)** — уже в контуре; категории `architecture` / `duplication` / `naming` / `patterns`. Список: `glint rules`.
2. **[golangci-lint](https://golangci-lint.run/)** v2 — см. `.golangci.yml`: `gosec`, `noctx`, `contextcheck`, `gocritic`, `dupl`, `funlen`, …
3. **[govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)** — отдельно (`make vulncheck`); в golangci-lint v2.5 нет встроенного govulncheck-linter.
4. Опционально позже (не подключено): [golangci-lint-legibility](https://pkg.go.dev/github.com/yowainwright/golangci-lint-legibility) — синтаксическая читаемость (глубота if, hoist bool).

### golangci-lint (`.golangci.yml`) — ужесточённый профиль

| Категория | Linters / пороги |
|-----------|------------------|
| **Security** | `gosec` (G104/G204 excluded — покрыты errcheck / intentional exec) |
| **Context** | `noctx`, `contextcheck`, `fatcontext` |
| **Errors** | `errorlint` (comparison), `errname`, `nilerr` |
| **Complexity** | `gocyclo` ≥18, `nestif` ≥7, `funlen` 100/55 lines/stmts |
| **DRY** | `dupl` threshold 80, `goconst` min 5 chars × 2 repeats |
| **Style** | `forbidigo` (fmt.Print/log stdlib в prod), `nonamedreturns`, `nolintlint`, `revive` + `early-return` |
| **Perf hints** | `prealloc`, `makezero`, `wastedassign`, `copyloopvar` |
| **K8s/API** | `musttag`, `nosprintfhostport`, `durationcheck` |

Debt backlog после ужесточения: ~111 findings (2026-08); чинить пакетами, не ослаблять пороги без ADR.

### govulncheck

```bash
make vulncheck   # go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

- **Exit 0** — по графу вызовов уязвимых символов не найдено.
- **Exit 3** — есть reachable CVE (часто stdlib: фикс = bump `go` в `go.mod` / CI image).
- Требует **go1.26.6+** (stdlib CVE на 1.26.5). Входит в `make check`; CI image `1.26-redos8`.

Tier «инквизиция» (CodeQL, Gobra, Gremlins): [docs/VERIFICATION_TIER.md](docs/VERIFICATION_TIER.md).

### Hardcore / «paranoia» (advisory)

| Команда | Что делает |
|---------|------------|
| `make lint-paranoid` | `.golangci.paranoid.yml` — `default: all` (~100 linters), жёсткие пороги |
| `make nilaway` | Uber NilAway по пакетам из `scripts/nilaway-packages.txt` |
| `make test-race` | `-race` + `-gcflags=all=-d=checkptr=2` |
| `make fuzz` | native fuzz (`FUZZ_PKG`, `FUZZ_FUNC`, `FUZZ_TIME`) |
| `make build-strict` | `vet` + `go build -a` (Go **не** имеет GCC `-werror`) |
| `make archlint` | go-arch-lint — слои `operators/` vs `pkg/sdk/` |
| `make mutation` | Gremlins mutation efficacy ≥ 55% на `pkg/sdk/config` |
| `make test-stress` | `-count=100` на критичных пакетах |
| `make check-paranoid` | всё выше + обычный `lint` + `vulncheck` |

**nilaway** не встроен в golangci-lint v2.5 — только отдельный бинарник. Первый прогон медленный (минуты на пакет).

**Fuzz:** corpus → `testdata/fuzz/FuzzConfigContentDigest/`; коммитить seed-кorpus после `-fuzz`.

```bash
make fuzz FUZZ_TIME=10m
go test ./pkg/sdk/config -run='^$' -fuzz=FuzzConfigContentDigest -fuzztime=10m
```


### Tests under linters

| Tool | On `*_test.go` | Notes |
|------|----------------|-------|
| **glint** | yes (same gate) | high + medium debt scan |
| **golangci** | yes for correctness | `errcheck` / `staticcheck` / `ineffassign` / `misspell` / `revive` (except unused-parameter) |
| **golangci size** | no | `funlen` / `dupl` / `gocyclo` / `nestif` / `goconst` remain off for tests — tables & fake clients are naturally long |
| **revive unused-parameter** | no on tests | interceptor stubs (`Get`/`List`/`Create`) omit unused args by design |

### Failed Condition / Failure clarity (domain)

1. Failed/Degraded → `status.failure` + Message с `fix:`.
2. Ready=False при UnusablePVC.
3. Degraded/Failure clear при healthy (см. TROUBLESHOOTING).

## Domain invariants (project rules)

Staticcheck cannot know TarantoolDB semantics. Encoded as tests + runtime guards:

1. **Never Ready=True** while `status.unusablePVCs` is non-empty.
2. **Never Ready=True** while rebalance phase/condition is active.
4. **Never embed passwords** into ConfigMap `config.yml` — only `{{ context.*_password }}` placeholders (resolved from pod Secret env). TCM `tcm.yml` lives in Secret `{instance}-tcm-config`, not ConfigMap.
5. **Job Get errors** must not be collapsed into `false` (rebalance `jobSucceeded`).
6. **Degraded/Failure** must clear when healthy (or UnusablePVC root cause gone).

## Bug → rule cycle

1. Reproduce / investigate a defect.
2. Search for siblings across the module.
3. Prefer a glint/golangci/domain test rule over a one-off fix.
4. No long-lived lint exceptions: they become a bug preserve (article: «заповедник багов»).

## Coverage bar

Aim for **≥95%** statement coverage on `./operators/tdb/...` and `./pkg/sdk/...` (enforced by `make cover`). Prefer **100%** on domain packages.

Honest exclusions that do not block the bar:

- `cmd/manager` / `cmd/tqe-manager` / `cmd/tcs-manager` `main()` and other process entrypoints
- `zz_generated*.go` (controller-gen)
- `SetupWithManager` and secondary-watch wiring in `tarantooldb_controller.go`
  (field indexers / mapFuncs / predicates; soft-excluded in `make cover` via awk
  for lines ≥600)

`make cover` uses `-coverpkg=./operators/tdb/...,./pkg/sdk/...` so leaf packages exercised via facades
(`network`, `recovery`, `meta`) count toward the total. Do not soft-exclude domain
reconcile code or add tests whose only purpose is raising the percentage.

```bash
make cover   # sdk+tdb total; fails if < 95%
# per package: go test ./pkg/sdk/PACKAGE -cover
#              go test ./operators/tdb/PACKAGE -cover
```

Literal 100% including manager wiring / generated deepcopy is not a goal.

### Known gap (post-SDK migration)

Pipeline moved into `pkg/sdk/pipeline`; many SDK packages are exercised only via controller/e2e facades.
Until integration tests cover the full reconcile graph, **`make cover` may sit below 95%** — treat raising coverage on `pipeline`, `ops`, `workload` reconcile paths as part of the migration exit criteria, not as optional polish.

## What this contour does *not* prove

Rules were written against this codebase; the curve shows conformance to *our* bar, not an independent quality oracle. Keep adding domain rules when production bugs escape.

Manual cluster matrix (`make e2e-matrix`) is **out of CI / make check** — run before prod promotion.

Layout: `test/matrix/{harness,tdb,tnt,tqe,tcs}` — **9 named cases** per product (`Test_1x1`, `Test_1x3`, `Test_Scale`, `Test_Backup`, `Test_Restore`, `Test_TLS`, `Test_PVCReplace`, `Test_PodRecovery`, `Test_FullLifecycle`). One case: `make e2e-matrix-one PKG=tdb|tnt|tqe|tcs RUN=Test_…`.
