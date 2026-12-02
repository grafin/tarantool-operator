//go:build matrix

package harness

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Step prints a live banner (stdout) and records it in the test log.
func Step(t *testing.T, format string, args ...any) {
	t.Helper()
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(os.Stdout, "\n==> [%s] %s\n", t.Name(), msg)
	t.Log(msg)
}

// Doing is a human-readable phase banner: what we do and why.
func Doing(t *testing.T, what, why string) {
	t.Helper()
	if why == "" {
		Step(t, "▸ %s", what)
		return
	}
	Step(t, "▸ %s — %s", what, why)
}

func shortenCmd(name string, args []string) string {
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, name)
	for _, a := range args {
		if len(a) > 120 {
			a = a[:117] + "..."
		}
		parts = append(parts, a)
	}
	s := strings.Join(parts, " ")
	if len(s) > 240 {
		return s[:237] + "..."
	}
	return s
}

func runQuiet(t *testing.T, dir string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := buf.String()
	if err != nil {
		return out, fmt.Errorf("%s %v: %w\n%s", name, args, err, out)
	}
	return out, nil
}

// Run streams stdout/stderr live and returns captured output.
func Run(t *testing.T, dir string, name string, args ...string) (string, error) {
	t.Helper()
	fmt.Fprintf(os.Stdout, "+ [%s] %s\n", t.Name(), shortenCmd(name, args))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	err := cmd.Run()
	out := buf.String()
	if err != nil {
		return out, fmt.Errorf("%s %v: %w\n%s", name, args, err, out)
	}
	return out, nil
}

func mustRun(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	out, err := Run(t, dir, name, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func helm(t *testing.T, args ...string) string {
	t.Helper()
	return mustRun(t, kitRoot(), "helm", args...)
}

func ensureNS(t *testing.T, ns string) {
	t.Helper()
	cmd := exec.Command("kubectl", "create", "namespace", ns, "--dry-run=client", "-o", "yaml")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("create ns dry-run: %v", err)
	}
	apply := exec.Command("kubectl", "apply", "-f", "-")
	apply.Stdin = bytes.NewReader(out)
	var buf bytes.Buffer
	apply.Stdout = io.MultiWriter(os.Stdout, &buf)
	apply.Stderr = io.MultiWriter(os.Stderr, &buf)
	fmt.Fprintf(os.Stdout, "+ [%s] kubectl apply ns %s\n", t.Name(), ns)
	if err := apply.Run(); err != nil {
		t.Fatalf("apply ns %s: %v\n%s", ns, err, buf.String())
	}
}

func renderClusterValues(t *testing.T, p Product) string {
	t.Helper()
	tmpl := filepath.Join(valuesDir(p), p.BaseTmpl)
	b, err := os.ReadFile(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	// App image.repository is a fully qualified ref (GitLab). Etcd/jobs use corp registry prefix.
	// global.imageRegistry must stay empty — a single prefix cannot cover both registries.
	repl := map[string]string{
		"__JOBS_IMAGE__":           p.JobsImage,
		"__APP_IMAGE_REPOSITORY__": p.AppImageRepo,
		"__APP_TAG__":              p.AppTag,
		"__ETCD_REPO__":            registry + "/" + p.EtcdRepo,
		"__ETCD_TAG__":             p.EtcdTag,
	}
	for k, v := range repl {
		s = strings.ReplaceAll(s, k, v)
	}
	if standEnabled() {
		s = strings.ReplaceAll(s, "storageClassName: standard", "storageClassName: "+standStorageClass())
	}
	f := filepath.Join(t.TempDir(), "cluster-base.yaml")
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func helmUpgradeCluster(t *testing.T, p Product, release, ns string, valueFiles ...string) {
	t.Helper()
	HelmUpgradeExtra(t, p, release, ns, valueFiles)
}

// HelmUpgradeExtra installs/upgrades a cluster release with optional extra --set values.
func HelmUpgradeExtra(t *testing.T, p Product, release, ns string, valueFiles []string, extraSet ...string) {
	t.Helper()
	Step(t, "helm upgrade %s -n %s values=%v extra=%v", release, ns, valueFiles, extraSet)
	ensureNS(t, ns)
	base := renderClusterValues(t, p)
	args := []string{
		"upgrade", "--install", release, filepath.Join(kitRoot(), p.ClusterChart),
		"-n", ns, "--create-namespace",
		"-f", base,
		"-f", valuesFile(p, "00-common.yaml"),
		"--set", "name=" + release,
	}
	for _, vf := range valueFiles {
		if !filepath.IsAbs(vf) {
			vf = valuesFile(p, vf)
		}
		args = append(args, "-f", vf)
	}
	for _, s := range extraSet {
		args = append(args, "--set", s)
	}
	for _, s := range StandHelmExtraSet(p) {
		args = append(args, "--set", s)
	}
	helm(t, args...)
}

func helmUninstallQuiet(t *testing.T, release, ns string) {
	t.Helper()
	_, _ = runQuiet(t, kitRoot(), "helm", "uninstall", release, "-n", ns)
}

// SyncClientPassword copies {release}-client-password from fromNS into toNS.
func SyncClientPassword(t *testing.T, fromNS, toNS, release string) {
	t.Helper()
	name := release + "-client-password"
	Step(t, "sync client password %s/%s → %s", fromNS, name, toNS)
	b64, err := runQuiet(t, kitRoot(), "kubectl", "-n", fromNS, "get", "secret", name,
		"-o", "jsonpath={.data.password}")
	b64 = strings.TrimSpace(b64)
	if err != nil || b64 == "" {
		t.Fatalf("SyncClientPassword: read %s/%s: %v out=%q", fromNS, name, err, b64)
	}
	manifest := fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: %s
  namespace: %s
  annotations:
    helm.sh/resource-policy: keep
type: Opaque
data:
  password: %s
`, name, toNS, b64)
	cmd := exec.Command("kubectl", "apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	fmt.Fprintf(os.Stdout, "+ [%s] kubectl apply secret %s/%s (from %s)\n", t.Name(), toNS, name, fromNS)
	if err := cmd.Run(); err != nil {
		t.Fatalf("SyncClientPassword apply %s/%s: %v\n%s", toNS, name, err, buf.String())
	}
}

func wipeNS(t *testing.T, p Product, ns string) {
	t.Helper()
	Step(t, "wipe ns=%s", ns)
	crs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", p.CRKind, "-o", "name")
	for _, cr := range strings.Fields(crs) {
		_, _ = runQuiet(t, kitRoot(), "kubectl", "-n", ns, "patch", cr, "--type", "json",
			"-p", `[{"op":"remove","path":"/metadata/finalizers"}]`)
	}
	_, _ = runQuiet(t, kitRoot(), "kubectl", "-n", ns, "delete", p.CRKind, "--all", "--wait=false", "--timeout=30s")
	releases, _ := runQuiet(t, kitRoot(), "helm", "list", "-n", ns, "-q")
	for _, r := range strings.Fields(releases) {
		fmt.Fprintf(os.Stdout, "+ [%s] helm uninstall %s -n %s\n", t.Name(), r, ns)
		helmUninstallQuiet(t, r, ns)
	}
	_, _ = runQuiet(t, kitRoot(), "kubectl", "-n", ns, "delete", "pvc,job,cronjob,pod", "--all",
		"--force", "--grace-period=0", "--wait=false")
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		out, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "pods", "--no-headers")
		n := 0
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l == "" || strings.Contains(l, "Completed") || strings.Contains(l, "Succeeded") ||
				strings.Contains(l, "No resources found") {
				continue
			}
			n++
		}
		if n == 0 {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Logf("wipeNS %s: pods still present after timeout", ns)
}

// JSONPath runs kubectl jsonpath on a resource.
func JSONPath(t *testing.T, p Product, ns, kind, name, path string) string {
	t.Helper()
	out, err := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", kind, name, "-o", "jsonpath="+path)
	if err != nil {
		t.Logf("jsonpath %s/%s %s: %v", kind, name, path, err)
		return ""
	}
	return strings.TrimSpace(out)
}

func waitReady(t *testing.T, p Product, ns, name string, wantStorage int, timeout time.Duration) {
	t.Helper()
	Step(t, "wait Ready %s/%s storage>=%d timeout=%s", ns, name, wantStorage, timeout)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ready := JSONPath(t, p, ns, p.CRKind, name, `{.status.conditions[?(@.type=="Ready")].status}`)
		phase := JSONPath(t, p, ns, p.CRKind, name, `{.status.phase}`)
		obs := JSONPath(t, p, ns, p.CRKind, name, `{.status.observedGeneration}`)
		if obs == "" {
			// Fallback for products that only stamp condition.observedGeneration (TDB).
			obs = JSONPath(t, p, ns, p.CRKind, name, `{.status.conditions[?(@.type=="Ready")].observedGeneration}`)
		}
		gen := JSONPath(t, p, ns, p.CRKind, name, `{.metadata.generation}`)
		pods, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "pods",
			"-l", p.RoleLabel+"=storage", "--no-headers")
		storage := 0
		for _, l := range strings.Split(pods, "\n") {
			if strings.Contains(l, "Running") {
				storage++
			}
		}
		line := fmt.Sprintf("wait %s/%s ready=%s phase=%s gen=%s/%s storage=%d", ns, name, ready, phase, obs, gen, storage)
		fmt.Fprintf(os.Stdout, "… [%s] %s\n", t.Name(), line)
		t.Log(line)
		if ready == "True" && phase == "Running" && storage >= wantStorage {
			og, _ := strconv.Atoi(obs)
			g, _ := strconv.Atoi(gen)
			if g == 0 || og >= g {
				Step(t, "Ready %s/%s", ns, name)
				return
			}
		}
		time.Sleep(5 * time.Second)
	}
	dumpReadyDebug(t, p, ns, name)
	t.Fatalf("timeout waiting Ready for %s/%s (want storage>=%d)", ns, name, wantStorage)
}

func dumpReadyDebug(t *testing.T, p Product, ns, name string) {
	t.Helper()
	fmt.Fprintf(os.Stderr, "=== dump Ready timeout %s/%s ===\n", ns, name)
	for _, args := range [][]string{
		{"-n", ns, "get", p.CRKind, name, "-o", "yaml"},
		{"-n", ns, "get", "pods,jobs", "-o", "wide"},
		{"-n", ns, "get", "events", "--sort-by=.lastTimestamp"},
	} {
		out, _ := runQuiet(t, kitRoot(), "kubectl", args...)
		fmt.Fprintln(os.Stderr, shortenOut(out))
	}
	jobs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "jobs", "-o", "name")
	for _, j := range strings.Fields(jobs) {
		if !strings.Contains(j, "bootstrap") && !strings.Contains(j, "config-publish") {
			continue
		}
		logs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "logs", "job/"+strings.TrimPrefix(j, "job.batch/"), "--tail=80")
		fmt.Fprintf(os.Stderr, "--- %s ---\n%s\n", j, logs)
	}
}

// ChaosDeletePod deletes a pod without waiting.
func ChaosDeletePod(t *testing.T, ns, pod string) {
	t.Helper()
	Step(t, "chaos delete pod %s/%s", ns, pod)
	mustRun(t, kitRoot(), "kubectl", "-n", ns, "delete", "pod", pod, "--wait=false")
}
