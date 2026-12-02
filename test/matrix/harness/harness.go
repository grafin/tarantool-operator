//go:build matrix

package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	rbacMu         sync.Mutex
	rbacNamespaces = map[string]map[string]struct{}{}
)

func operatorRBACKey(p Product) string {
	return p.OperatorNS + "/" + p.OperatorRelease
}

func registerSecretNS(t *testing.T, p Product, nss ...string) {
	t.Helper()
	if !p.SecretNamespacesRBAC {
		return
	}
	rbacMu.Lock()
	defer rbacMu.Unlock()
	key := operatorRBACKey(p)
	if rbacNamespaces[key] == nil {
		rbacNamespaces[key] = map[string]struct{}{}
	}
	if standEnabled() {
		for _, ns := range nss {
			ensureNS(t, ns)
			if _, ok := rbacNamespaces[key][ns]; ok {
				continue
			}
			rbacNamespaces[key][ns] = struct{}{}
			applyStandSecretRBAC(t, p, ns)
		}
		return
	}
	for _, ns := range nss {
		ensureNS(t, ns)
		rbacNamespaces[key][ns] = struct{}{}
	}
	list := make([]string, 0, len(rbacNamespaces[key]))
	for ns := range rbacNamespaces[key] {
		list = append(list, ns)
	}
	sort.Strings(list)
	nsJSON, err := json.Marshal(list)
	if err != nil {
		t.Fatalf("marshal secretNamespaces: %v", err)
	}
	args := []string{"upgrade", p.OperatorRelease, filepath.Join(kitRoot(), p.OperatorChart),
		"-n", p.OperatorNS, "--reuse-values",
		"--set-json", fmt.Sprintf("rbac.secretNamespaces=%s", string(nsJSON)),
		"--wait", "--timeout", "3m"}
	helm(t, args...)
	if sel := strings.TrimSpace(p.OperatorDeploySelector); sel != "" {
		_, _ = cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "rollout", "status", "deployment",
			"-l", sel, "--timeout=180s")
	}
}

var nsSafe = regexp.MustCompile(`[^a-z0-9-]+`)

// Harness is a fully isolated matrix case: own namespaces, MinIO, fixtures, cleanup.
type Harness struct {
	Product
	t       *testing.T
	id      string
	ns      string
	release string
	key     string
	minioNS string
	tls     bool
}

// NewHarness starts a parallel-safe case. id becomes namespace suffix: {NSPrefix}-<id>.
func NewHarness(t *testing.T, product Product, id string, tls bool) *Harness {
	t.Helper()
	t.Parallel()
	if err := sharedSetup(product); err != nil {
		t.Fatalf("shared setup: %v", err)
	}

	id = strings.ToLower(id)
	id = nsSafe.ReplaceAllString(id, "-")
	id = strings.Trim(id, "-")
	if len(id) > 40 {
		id = id[:40]
	}
	ns := product.NSPrefix + "-" + id
	h := &Harness{
		Product: product,
		t:       t,
		id:      id,
		ns:      ns,
		release: "demo",
		key:     fmt.Sprintf("matrix-%s-%d", id, time.Now().UnixNano()),
		minioNS: ns,
		tls:     tls,
	}
	registerSecretNS(t, product, h.ns)
	h.PrepareNS(h.ns)
	return h
}

func (h *Harness) withTLS(files ...string) []string {
	if !h.tls {
		return files
	}
	out := append([]string{}, files...)
	return append(out, "00-tls.yaml")
}

func (h *Harness) NS() string { return h.ns }

func (h *Harness) Release() string { return h.release }

func (h *Harness) Key() string { return h.key }

func (h *Harness) TLS() bool { return h.tls }

func (h *Harness) RestoreNS(kind, topo string) string {
	return fmt.Sprintf("%s-rst-%s-%s", h.ns, kind, topo)
}

func (h *Harness) PeerNS() string { return h.ns + "-peer" }

// PrepareNS ensures ns exists and registers cleanup.
func (h *Harness) PrepareNS(ns string) {
	h.t.Helper()
	ensureNS(h.t, ns)
	if h.SecretNamespacesRBAC {
		registerSecretNS(h.t, h.Product, ns)
	}
	wipeNS(h.t, h.Product, ns)
	h.t.Cleanup(func() {
		h.t.Logf("cleanup ns=%s", ns)
		wipeNS(h.t, h.Product, ns)
	})
}

// WithMinio installs MinIO helm release into the case namespace.
func (h *Harness) WithMinio() {
	h.t.Helper()
	Step(h.t, "MinIO → ns=%s", h.ns)
	chart := filepath.Join(chartsDir(), "minio")
	args := []string{"upgrade", "--install", "matrix-minio", chart,
		"-n", h.ns, "--create-namespace",
		"--set", "jobsImage=" + h.JobsImage,
		"--wait", "--timeout", "5m",
	}
	for _, s := range standMinioHelmSets() {
		args = append(args, "--set", s)
	}
	helm(h.t, args...)
}

// WithFixtures installs Secrets via Helm in ns.
func (h *Harness) WithFixtures(ns string, tls, s3 bool) {
	h.t.Helper()
	Step(h.t, "fixtures → ns=%s tls=%v s3=%v", ns, tls, s3)
	ensureNS(h.t, ns)
	registerSecretNS(h.t, h.Product, ns)
	chart := filepath.Join(chartsDir(), "fixtures")
	args := []string{"upgrade", "--install", "matrix-fixtures", chart, "-n", ns, "--create-namespace"}
	if tls {
		args = append(args, "--set", "tls.enabled=true")
	}
	if s3 {
		args = append(args,
			"--set", "s3.enabled=true",
			"--set", "s3.minioNamespace="+h.minioNS,
		)
	}
	helm(h.t, args...)
}

// Upgrade helm-upgrades the cluster with value files.
func (h *Harness) Upgrade(valueFiles ...string) {
	h.t.Helper()
	helmUpgradeCluster(h.t, h.Product, h.release, h.ns, h.withTLS(valueFiles...)...)
}

// UpgradeExtra helm-upgrades with extra --set values.
func (h *Harness) UpgradeExtra(valueFiles []string, extraSet ...string) {
	h.t.Helper()
	HelmUpgradeExtra(h.t, h.Product, h.release, h.ns, h.withTLS(valueFiles...), extraSet...)
}

// UpgradePeer helm-upgrades the peer cluster release.
func (h *Harness) UpgradePeer(valueFiles ...string) {
	h.t.Helper()
	helmUpgradeCluster(h.t, h.Product, "peer", h.PeerNS(), h.withTLS(valueFiles...)...)
}

// Wait blocks until the cluster is Ready with at least wantStorage running storage pods.
func (h *Harness) Wait(wantStorage int, timeout time.Duration) {
	h.t.Helper()
	waitReady(h.t, h.Product, h.ns, h.release, wantStorage, scaleTimeout(timeout))
}

// WaitInNS waits for Ready in an arbitrary namespace/release.
func (h *Harness) WaitInNS(ns, release string, wantStorage int, timeout time.Duration) {
	h.t.Helper()
	waitReady(h.t, h.Product, ns, release, wantStorage, scaleTimeout(timeout))
}

// Seed writes the control data key.
func (h *Harness) Seed() {
	h.t.Helper()
	Doing(h.t, "пишем контрольный ключ", h.key)
	writeKey(h.t, h.Product, h.ns, h.release, h.key)
}

// Assert verifies the control data key is readable.
func (h *Harness) Assert(label string) {
	h.t.Helper()
	Doing(h.t, "проверяем, что ключ ещё читается", label)
	assertKey(h.t, h.Product, h.ns, h.release, h.key, label)
}

// AssertInNS verifies the key in another namespace/release.
func (h *Harness) AssertInNS(ns, release, label string) {
	h.t.Helper()
	assertKey(h.t, h.Product, ns, release, h.key, label)
}

// RestoreTo installs and runs a restore into a fresh namespace.
func (h *Harness) RestoreTo(kind, topo string, wantStorage int, installValues, runValues string) {
	h.t.Helper()
	ns := h.RestoreNS(kind, topo)
	Doing(h.t, "restore "+kind+"/"+topo+" → "+ns, "install → Ready → run restore → fingerprint")
	h.PrepareNS(ns)
	h.WithFixtures(ns, h.tls, true)
	SyncClientPassword(h.t, h.ns, ns, "demo")
	const noGen = "clientPasswordSecret.create=false"
	HelmUpgradeExtra(h.t, h.Product, "demo", ns, h.withTLS(installValues), noGen)
	waitReady(h.t, h.Product, ns, "demo", wantStorage, 15*time.Minute)
	HelmUpgradeExtra(h.t, h.Product, "demo", ns, h.withTLS(installValues, runValues), noGen)
	deadline := time.Now().Add(12 * time.Minute)
	for time.Now().Before(deadline) {
		fp := JSONPath(h.t, h.Product, ns, h.Product.RestoreCRKind, "demo-restore", `{.status.fingerprint}`)
		ready := JSONPath(h.t, h.Product, ns, h.CRKind, "demo", `{.status.conditions[?(@.type=="Ready")].status}`)
		phase := JSONPath(h.t, h.Product, ns, h.CRKind, "demo", `{.status.phase}`)
		restorePhase := JSONPath(h.t, h.Product, ns, h.Product.RestoreCRKind, "demo-restore", `{.status.phase}`)
		fmt.Fprintf(os.Stdout, "… [%s] restore %s fp=%q ready=%s phase=%s restorePhase=%s\n", h.t.Name(), ns, fp, ready, phase, restorePhase)
		if fp != "" && ready == "True" && phase == "Running" && restorePhase == "Succeeded" {
			break
		}
		time.Sleep(5 * time.Second)
	}
	assertKey(h.t, h.Product, ns, "demo", h.key, "restore-"+kind+"-"+topo+"→"+ns)
}

// RunBackupRestore runs backup jobs and restore flows for a topology.
func (h *Harness) RunBackupRestore(mode, topo string, wantStorage int, backupFile string, modes []string, boxInstall, boxRun, hotInstall, hotRun, coldInstall, coldRun string) {
	h.t.Helper()
	h.Upgrade(backupFile)
	h.Wait(wantStorage, 5*time.Minute)
	h.Assert("pre-backup-" + topo)
	for _, bm := range modes {
		Doing(h.t, mode+": backup Job "+bm+" ("+topo+")", "из CronJob")
		TriggerBackupJob(h.t, h.Product, h.ns, bm)
	}
	h.Assert("post-backup-" + topo)
	Doing(h.t, mode+": restore box → "+topo, "includeWal overlays continuous wal/")
	h.RestoreTo("box", topo, wantStorage, boxInstall, boxRun)
	if hotInstall != "" {
		Doing(h.t, mode+": restore hot-memtx → "+topo, "includeWal overlays continuous wal/")
		h.RestoreTo("hot", topo, wantStorage, hotInstall, hotRun)
	}
	if coldInstall != "" {
		Doing(h.t, mode+": restore replica-cold → "+topo, "RF≥2 cold base + wal overlay")
		h.RestoreTo("cold", topo, wantStorage, coldInstall, coldRun)
	}
	h.Assert("demo-after-restore-" + topo)
}
