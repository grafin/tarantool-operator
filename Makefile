CONTROLLER_GEN ?= go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.16.5
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@latest
NILAWAY ?= go run go.uber.org/nilaway/cmd/nilaway@latest
GO_ARCH_LINT ?= go run github.com/fe3dback/go-arch-lint@v1.16.0
GREMLINS ?= gremlins
MUTATION_PKG ?= ./pkg/sdk/config
MUTATION_EFFICACY ?= 55
STRESS_COUNT ?= 100
STRESS_PKGS ?= ./pkg/sdk/config/... ./pkg/sdk/discovery/... ./pkg/sdk/instance/...
# Fuzz defaults (override: make fuzz FUZZ_TIME=5m FUZZ_PKG=./pkg/sdk/config)
FUZZ_PKG ?= ./pkg/sdk/config
FUZZ_FUNC ?= FuzzConfigContentDigest
FUZZ_TIME ?= 30s
# Pin for CI (go-builder has no glint in PATH). Override: GLINT=glint make glint
GLINT ?= go run github.com/aiseeq/glint/cmd/glint@v1.4.2

.PHONY: generate test test-race test-stress vet lint lint-paranoid archlint mutation nilaway fuzz vulncheck build-strict glint glint-readability build tidy check check-paranoid e2e e2e-kind e2e-matrix e2e-matrix-one verify-crd verify-platform-labels verify-product-imports verify-open cover charts-sync-crd charts-apply-crd charts-pack-base-operator charts-deps charts-lint charts-lint-ci cookbook-verify stand-test release-gate release-gate-ce-smoke

tidy:
	go mod tidy

generate:
	$(CONTROLLER_GEN) object paths="./pkg/sdk/api/common/..."
	$(CONTROLLER_GEN) object paths="./operators/tt/api/..."
	$(CONTROLLER_GEN) object paths="./operators/tdb/api/..."
	$(CONTROLLER_GEN) object paths="./operators/tqe/api/..."
	$(CONTROLLER_GEN) object paths="./operators/tcs/api/..."
	$(CONTROLLER_GEN) crd:crdVersions=v1,generateEmbeddedObjectMeta=true paths="./operators/tt/api/..." output:crd:artifacts:config=config/crd/bases
	$(CONTROLLER_GEN) crd:crdVersions=v1,generateEmbeddedObjectMeta=true paths="./operators/tdb/api/..." output:crd:artifacts:config=config/crd/bases
	$(CONTROLLER_GEN) crd:crdVersions=v1,generateEmbeddedObjectMeta=true paths="./operators/tqe/api/..." output:crd:artifacts:config=config/crd/bases
	$(CONTROLLER_GEN) crd:crdVersions=v1,generateEmbeddedObjectMeta=true paths="./operators/tcs/api/..." output:crd:artifacts:config=config/crd/bases
	$(MAKE) charts-sync-crd
	@echo "NOTE: run make verify-crd after API changes (optional EXTERNAL_CRD=…)."

charts-sync-crd:
	mkdir -p charts/tdb-operator/files/crds charts/tqe-operator/files/crds charts/tcs-operator/files/crds
	cp config/crd/bases/tarantool.example.org_tdbclusters.yaml \
		charts/tdb-operator/files/crds/tdbcluster.yaml
	cp config/crd/bases/tarantool.example.org_tdbstorages.yaml \
		charts/tdb-operator/files/crds/tdbstorage.yaml
	cp config/crd/bases/tarantool.example.org_tdbrouters.yaml \
		charts/tdb-operator/files/crds/tdbrouters.yaml
	cp config/crd/bases/tarantool.example.org_tdbbackups.yaml \
		charts/tdb-operator/files/crds/tdbbackup.yaml
	cp config/crd/bases/tarantool.example.org_tdbrestores.yaml \
		charts/tdb-operator/files/crds/tdbrestore.yaml
	cp config/crd/bases/tarantool.example.org_ttclusters.yaml \
		charts/tdb-operator/files/crds/ttcluster.yaml
	cp config/crd/bases/tarantool.example.org_ttreplicasets.yaml \
		charts/tdb-operator/files/crds/ttreplicaset.yaml
	cp config/crd/bases/queue.dataplatform.vk.team_tqeclusters.yaml \
		charts/tqe-operator/files/crds/tqecluster.yaml
	cp config/crd/bases/queue.dataplatform.vk.team_tqestorages.yaml \
		charts/tqe-operator/files/crds/tqestorage.yaml
	cp config/crd/bases/queue.dataplatform.vk.team_tqerouters.yaml \
		charts/tqe-operator/files/crds/tqerouters.yaml
	cp config/crd/bases/queue.dataplatform.vk.team_tqebackups.yaml \
		charts/tqe-operator/files/crds/tqebackup.yaml
	cp config/crd/bases/queue.dataplatform.vk.team_tqerestores.yaml \
		charts/tqe-operator/files/crds/tqerestore.yaml
	cp config/crd/bases/tarantool.example.org_ttclusters.yaml \
		charts/tqe-operator/files/crds/ttcluster.yaml
	cp config/crd/bases/tarantool.example.org_ttreplicasets.yaml \
		charts/tqe-operator/files/crds/ttreplicaset.yaml
	cp config/crd/bases/columnstore.dataplatform.vk.team_tcsclusters.yaml \
		charts/tcs-operator/files/crds/tcscluster.yaml
	cp config/crd/bases/columnstore.dataplatform.vk.team_tcsaggregators.yaml \
		charts/tcs-operator/files/crds/tcsaggregator.yaml
	cp config/crd/bases/columnstore.dataplatform.vk.team_tcsbackups.yaml \
		charts/tcs-operator/files/crds/tcsbackup.yaml
	cp config/crd/bases/columnstore.dataplatform.vk.team_tcsrestores.yaml \
		charts/tcs-operator/files/crds/tcsrestore.yaml
	cp config/crd/bases/tarantool.example.org_ttclusters.yaml \
		charts/tcs-operator/files/crds/ttcluster.yaml
	cp config/crd/bases/tarantool.example.org_ttreplicasets.yaml \
		charts/tcs-operator/files/crds/ttreplicaset.yaml

# Out-of-band CRD apply (when crds.install=false). Safe on upgrade; uses SSA.
charts-apply-crd:
	kubectl apply --server-side --force-conflicts \
		-f charts/tdb-operator/files/crds/
	kubectl apply --server-side --force-conflicts \
		-f charts/tqe-operator/files/crds/
	kubectl apply --server-side --force-conflicts \
		-f charts/tcs-operator/files/crds/

# charts-sync-tdb-cr removed: multi-CR only (no legacy TarantoolDB template).

charts-deps: charts-pack-base-operator charts-pack-base-app
	helm dependency update ./charts/tqe-operator
	helm dependency update ./charts/tcs-operator
	helm dependency update ./charts/tdb-operator
	helm dependency update ./charts/tarantooldb
	helm dependency update ./charts/tarantool-sample
	helm dependency update ./charts/tarantool-queue
	helm dependency update ./charts/tarantool-columnstore

charts-pack-base-app:
	helm package ./charts/tarantool-base-app -d /tmp
	cp /tmp/tarantool-base-app-0.1.0.tgz ./charts/tarantooldb/charts/
	cp /tmp/tarantool-base-app-0.1.0.tgz ./charts/tarantool-sample/charts/
	cp /tmp/tarantool-base-app-0.1.0.tgz ./charts/tarantool-queue/charts/
	cp /tmp/tarantool-base-app-0.1.0.tgz ./charts/tarantool-columnstore/charts/

charts-pack-base-operator:
	helm package ./charts/tarantool-base-operator -d /tmp
	cp /tmp/tarantool-base-operator-0.1.0.tgz ./charts/tqe-operator/charts/
	cp /tmp/tarantool-base-operator-0.1.0.tgz ./charts/tcs-operator/charts/

charts-lint: charts-deps
	$(MAKE) charts-lint-ci

# CI: vendored Chart.lock + subcharts in git; skip helm package/dependency update.
charts-lint-ci:
	helm lint ./charts/tdb-operator ./charts/tarantooldb ./charts/tarantool-sample \
		./charts/tqe-operator ./charts/tarantool-queue \
		./charts/tcs-operator ./charts/tarantool-columnstore
	helm template smoke ./charts/tarantooldb -n tdb-demo >/dev/null
	helm template smoke ./charts/tarantooldb -n tdb-demo -f ./charts/tarantooldb/examples/ce.yaml >/dev/null
	@if ! helm template smoke ./charts/tarantooldb -n tdb-demo | grep -q 'kind: TdbCluster'; then \
		echo "ERROR: chart must render TdbCluster" >&2; exit 1; fi
	helm template smoke ./charts/tdb-operator -n tdb-system >/dev/null
	helm template smoke ./charts/tarantool-queue -n tqe-demo >/dev/null
	helm template smoke ./charts/tqe-operator -n tqe-system >/dev/null
	helm template smoke ./charts/tarantool-columnstore -n tcs-demo >/dev/null
	helm template smoke ./charts/tcs-operator -n tcs-system >/dev/null
	@helm template smoke ./charts/tdb-operator -n tdb-system | grep -q 'kind: CustomResourceDefinition'
	@helm template smoke ./charts/tqe-operator -n tqe-system | grep -q 'kind: CustomResourceDefinition'
	@helm template smoke ./charts/tcs-operator -n tcs-system | grep -q 'kind: CustomResourceDefinition'
	@if helm template smoke ./charts/tdb-operator -n tdb-system --set crds.install=false | grep -q 'kind: CustomResourceDefinition'; then \
		echo "ERROR: CRD rendered when crds.install=false" >&2; exit 1; fi
	@if helm template smoke ./charts/tqe-operator -n tqe-system --set crds.install=false | grep -q 'kind: CustomResourceDefinition'; then \
		echo "ERROR: TQE CRD rendered when crds.install=false" >&2; exit 1; fi
	@if helm template smoke ./charts/tcs-operator -n tcs-system --set crds.install=false | grep -q 'kind: CustomResourceDefinition'; then \
		echo "ERROR: TCS CRD rendered when crds.install=false" >&2; exit 1; fi
	@if helm template smoke ./charts/tarantool-queue -n tqe-demo | grep -q 'queue\.dataplatform\.vk\.team/jobs-serviceaccount'; then \
		echo "ERROR: TQE chart still uses product-domain jobs-serviceaccount annotation" >&2; exit 1; fi
	@if helm template smoke ./charts/tarantool-columnstore -n tcs-demo | grep -q 'columnstore\.dataplatform\.vk\.team/jobs-serviceaccount'; then \
		echo "ERROR: TCS chart still uses product-domain jobs-serviceaccount annotation" >&2; exit 1; fi
	@if ! helm template smoke ./charts/tarantool-queue -n tqe-demo | grep -q 'tarantool\.example\.org/jobs-serviceaccount'; then \
		echo "ERROR: TQE chart missing platform jobs-serviceaccount annotation" >&2; exit 1; fi

cookbook-verify:
	./scripts/verify-cookbook.sh

# VKCS stand smoke (run on bastion with repo synced). See docs/STAND.md.
stand-test:
	bash ./scripts/stand-test-all.sh

verify-crd:
	bash ./scripts/verify-crd.sh

verify-platform-labels:
	bash ./scripts/verify-platform-labels.sh

verify-product-imports:
	bash ./scripts/verify-product-imports.sh

verify-open:
	bash ./scripts/verify-open.sh
	GOPRIVATE= GOFLAGS=-mod=readonly go build ./...

release-gate:
	bash ./scripts/verify-release-gate.sh

release-gate-ce-smoke:
	helm template smoke ./charts/tarantooldb -n tdb-demo -f ./charts/tarantooldb/examples/ce.yaml >/dev/null

test:
	go test ./... -count=1

# Race detector + checkptr (stdlib nil-pointer checks in tests).
test-race:
	go test -race -count=1 -gcflags=all=-d=checkptr=2 ./...

# Stress flaky/race-prone packages (not full ./... — too slow in CI).
test-stress:
	go test -count=$(STRESS_COUNT) $(STRESS_PKGS)

# Layer boundaries (operators → sdk, sdk ↛ product Kind). See .go-arch-lint.yml and pkg/sdk/ARCHITECTURE.md.
archlint:
	$(GO_ARCH_LINT) check

# Mutation testing efficacy gate (requires: go install github.com/go-gremlins/gremlins/cmd/gremlins@latest).
mutation:
	$(GREMLINS) unleash $(MUTATION_PKG) --config gremlins.yml --threshold-efficacy $(MUTATION_EFFICACY)

lint:
	$(GOLANGCI_LINT) run ./...

# All linters enabled (see .golangci.paranoid.yml). Advisory until debt cleared.
lint-paranoid:
	$(GOLANGCI_LINT) run -c .golangci.paranoid.yml ./...

# Uber NilAway — nil→dereference paths (slow; scoped packages in scripts/nilaway-packages.txt).
nilaway:
	@pkg=$$(grep -v '^\#' scripts/nilaway-packages.txt | grep -v '^$$' | tr '\n' ' '); \
	$(NILAWAY) -exclude-test-files $$pkg

# Native Go fuzzing (Go 1.18+). Corpus stored in testdata/fuzz/Fuzz*/.
fuzz:
	go test $(FUZZ_PKG) -run='^$$' -fuzz=$(FUZZ_FUNC) -fuzztime=$(FUZZ_TIME)

# CVE graph (stdlib + deps).
vulncheck:
	$(GOVULNCHECK) ./...

# Go has no GCC-style -werror: vet + full rebuild (-a) is the strict build gate.
build-strict: vet
	CGO_ENABLED=0 go build -trimpath -a -o bin/manager ./cmd/manager
	CGO_ENABLED=0 go build -trimpath -a -o bin/manager-ce ./cmd/manager-ce
	CGO_ENABLED=0 go build -trimpath -a -o bin/manager-ee ./cmd/manager-ee
	CGO_ENABLED=0 go build -trimpath -a -o bin/tqe-manager ./cmd/tqe-manager
	CGO_ENABLED=0 go build -trimpath -a -o bin/tcs-manager ./cmd/tcs-manager
	CGO_ENABLED=0 go build -trimpath -a -o bin/tdb-im ./cmd/instance-manager

# Domain coverage bar: ./operators/tdb/... ./pkg/sdk/... ≥95% (see QUALITY.md).
# Soft-excludes: zz_generated*.go, SetupWithManager / watch wiring (tarantooldb_controller.go lines ≥600).
cover:
	@# -coverpkg so leaf packages (network/recovery/meta) exercised via facades count.
	go test ./operators/tdb/... ./pkg/sdk/... -coverpkg=./operators/tdb/...,./pkg/sdk/... -coverprofile=coverage.raw -covermode=atomic
	@# Exclude generated deepcopy and manager wiring (module path contains ":" — match by filename regex).
	@python3 -c 'import re; p=re.compile(r"tarantooldb_controller\.go:(\d+)"); f=open("coverage.raw"); out=open("coverage.out","w"); \
exec("for i,l in enumerate(f):\n" \
"  if i==0:\n    out.write(l); continue\n" \
"  if \"zz_generated\" in l:\n    continue\n" \
"  m=p.search(l)\n" \
"  if m and int(m.group(1))>=600:\n    continue\n" \
"  out.write(l)\n"); out.close()'
	@go tool cover -func=coverage.out | tee /dev/stderr | awk '/^total:/{pct=$$NF; gsub(/%/,"",pct); if (pct+0 < 95) { print "cover: sdk+tdb total " pct "% < 95%"; exit 1 } else { print "cover: sdk+tdb total " pct "%" }}'

# Operator contract e2e (fake client).
e2e:
	go test ./test/e2e/ -count=1 -v

# Kind wiring e2e (SKIP if kind not installed).
e2e-kind:
	./test/e2e/kind.sh

# Manual data-matrix on a real cluster via Helm only (NOT in CI / make check / make test).
# Requires: kubectl, helm, docker; KUBE_CONTEXT=docker-desktop; USE_LOCAL_OPERATOR=1.
# Tests use t.Parallel() — each case owns NS/MinIO/fixtures.
e2e-matrix:
	go test -tags=matrix ./test/matrix/tdb ./test/matrix/tnt ./test/matrix/tqe ./test/matrix/tcs -count=1 -v -timeout 3h -parallel 1

# One test at a time (debug). Examples:
#   make e2e-matrix-one PKG=tdb RUN=Test_1x1
#   make e2e-matrix-one PKG=tnt RUN=Test_1x1
#   make e2e-matrix-one PKG=tdb RUN=Test_Backup
#   make e2e-matrix-one PKG=tdb RUN=Test_FullLifecycle
#   make e2e-matrix-one PKG=tdb RUN=Test_TLS
e2e-matrix-one:
	@test -n "$(PKG)" || (echo 'set PKG=tdb|tnt|tqe|tcs' >&2; exit 2)
	@test -n "$(RUN)" || (echo 'set RUN=Test_1x1|Test_FullLifecycle|...' >&2; exit 2)
	go test -tags=matrix ./test/matrix/$(PKG) -count=1 -v -timeout 3h -parallel 1 -run '^$(RUN)$$'

vet:
	go vet ./...

# Quality contour: generate → vet → unit tests → race → glint → lint → arch → CRD → vulncheck.
check: generate vet test test-race glint lint archlint verify-crd verify-platform-labels verify-product-imports vulncheck

# Hardcore advisory stack (NOT required for merge yet).
check-paranoid: generate vet test-race lint lint-paranoid nilaway fuzz vulncheck build-strict

# Agent-oriented static analysis (go run — works in CI go-builder).
glint:
	$(GLINT) check ./...

# Advisory readability/DRY/clarity debt (medium+).
glint-readability:
	$(GLINT) check ./... -s medium

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/manager ./cmd/manager
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/manager-ce ./cmd/manager-ce
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/manager-ee ./cmd/manager-ee
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/tqe-manager ./cmd/tqe-manager
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/tcs-manager ./cmd/tcs-manager
