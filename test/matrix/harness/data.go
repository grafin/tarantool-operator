//go:build matrix

package harness

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	"tarantool-operator/pkg/sdk/tt"
)

var reTrueFalse = regexp.MustCompile(`\b(true|false)\b`)

func ttSSLFlags(t *testing.T, p Product, ns, release, pod string) string {
	t.Helper()
	if strings.TrimSpace(p.TLSSpecJSONPath) == "" {
		return ""
	}
	en := JSONPath(t, p, ns, p.CRKind, release, p.TLSSpecJSONPath)
	if en != "true" {
		return ""
	}
	execArgs := append([]string{"-n", ns, "exec", pod, "-c", "tarantool", "--"}, tt.ShellInlineCommand(tt.MatrixTLSCACheckScript())...)
	if _, err := runQuiet(t, kitRoot(), "kubectl", execArgs...); err == nil {
		return "--sslcafile /etc/tarantool/tls/ca.crt --sslcertfile /etc/tarantool/tls/tls.crt --sslkeyfile /etc/tarantool/tls/tls.key"
	}
	return "--sslcafile /etc/tarantool/tls/tls.crt --sslcertfile /etc/tarantool/tls/tls.crt --sslkeyfile /etc/tarantool/tls/tls.key"
}

func storageAdvertiseHost(pod string) string {
	headless := pod
	if i := strings.LastIndex(pod, "-"); i > 0 {
		headless = pod[:i]
	}
	return pod + "." + headless
}

func adminEval(t *testing.T, p Product, ns, release, pod, lua string) (string, error) {
	t.Helper()
	host := storageAdvertiseHost(pod)
	script := tt.MatrixAdminEvalScript(p.TTPath, host, ttSSLFlags(t, p, ns, release, pod))
	cmd := tt.ShellInlineCommand(script)
	args := append([]string{"-n", ns, "exec", "-i", pod, "-c", "tarantool", "--"}, cmd...)
	c := exec.Command("kubectl", args...)
	c.Stdin = strings.NewReader(lua)
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	err := c.Run()
	out := buf.String()
	if err != nil {
		fmt.Fprintf(os.Stderr, "… [%s] adminEval %s/%s err=%v out=%s\n", t.Name(), ns, pod, err, shortenOut(out))
	}
	return out, err
}

func shortenOut(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

func listStoragePods(t *testing.T, p Product, ns string) []string {
	t.Helper()
	out, _ := Run(t, kitRoot(), "kubectl", "-n", ns, "get", "pods",
		"-l", p.RoleLabel+"=storage", "--no-headers")
	var pods []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[2] == "Running" {
			pods = append(pods, f[0])
		}
	}
	return pods
}

// PickPrimary returns a running RW storage pod.
func PickPrimary(t *testing.T, p Product, ns, release string) (string, error) {
	t.Helper()
	for _, pod := range listStoragePods(t, p, ns) {
		out, err := adminEval(t, p, ns, release, pod, "return tostring(box.info.ro)")
		if err != nil {
			t.Logf("PickPrimary %s: %v", pod, err)
			continue
		}
		if reTrueFalse.FindString(out) == "false" {
			return pod, nil
		}
	}
	return "", fmt.Errorf("no RW storage in %s", ns)
}

// PickReplica returns a running RO storage pod.
func PickReplica(t *testing.T, p Product, ns, release string) (string, error) {
	t.Helper()
	for _, pod := range listStoragePods(t, p, ns) {
		out, err := adminEval(t, p, ns, release, pod, "return tostring(box.info.ro)")
		if err != nil {
			t.Logf("PickReplica %s: %v", pod, err)
			continue
		}
		if reTrueFalse.FindString(out) == "true" {
			return pod, nil
		}
	}
	return "", fmt.Errorf("no RO storage in %s", ns)
}

func writeKey(t *testing.T, p Product, ns, release, key string) {
	t.Helper()
	lua := fmt.Sprintf(`
local s = box.schema.space.create('e2e_matrix', {if_not_exists=true, engine='memtx'})
if not s.index.primary then s:create_index('primary', {parts={1,'string'}}) end
s:replace{'%s','alive'}
box.snapshot()
return s:get{'%s'}[2]
`, key, key)
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		primary, err := PickPrimary(t, p, ns, release)
		if err == nil {
			out, err := adminEval(t, p, ns, release, primary, lua)
			if err == nil && strings.Contains(out, "alive") {
				t.Logf("seed ok on %s key=%s", primary, key)
				return
			}
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("writeKey failed for %s/%s", ns, release)
}

func assertKey(t *testing.T, p Product, ns, release, key, label string) {
	t.Helper()
	lua := fmt.Sprintf(`local t=box.space.e2e_matrix and box.space.e2e_matrix:get{'%s'}; return t and t[2] or 'MISSING'`, key)
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		for _, pod := range listStoragePods(t, p, ns) {
			ready := JSONPath(t, p, ns, "pod", pod, `{.status.conditions[?(@.type=="Ready")].status}`)
			if ready != "True" {
				continue
			}
			out, err := adminEval(t, p, ns, release, pod, lua)
			if err == nil && strings.Contains(out, "alive") {
				t.Logf("✅ %s: data key alive on %s", label, pod)
				return
			}
		}
		time.Sleep(5 * time.Second)
	}
	t.Fatalf("❌ %s: data key MISSING in %s/%s", label, ns, release)
}

// AssertNoStorageSTS verifies cntdb cutover removed storage StatefulSets.
func AssertNoStorageSTS(t *testing.T, p Product, ns, release string) {
	t.Helper()
	Step(t, "assert no storage StatefulSet ns=%s", ns)
	out, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "statefulset",
		"-l", "app.kubernetes.io/instance="+release, "--no-headers")
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), "storage") {
			t.Fatalf("STS cutover: unexpected storage StatefulSet: %s", line)
		}
	}
	Step(t, "✅ STS cutover: no storage StatefulSet")
}

// AssertStorageResources checks tarantool container requests/limits on a Ready storage pod.
func AssertStorageResources(t *testing.T, p Product, ns, reqCPU, reqMem, limCPU, limMem string) {
	t.Helper()
	Step(t, "assert storage resources req=%s/%s lim=%s/%s ns=%s", reqCPU, reqMem, limCPU, limMem, ns)
	deadline := time.Now().Add(2 * time.Minute)
	var last string
	for time.Now().Before(deadline) {
		pods := listStoragePods(t, p, ns)
		for _, pod := range pods {
			ready := JSONPath(t, p, ns, "pod", pod, `{.status.conditions[?(@.type=="Ready")].status}`)
			if ready != "True" {
				continue
			}
			gotReqCPU := JSONPath(t, p, ns, "pod", pod, `{.spec.containers[?(@.name=="tarantool")].resources.requests.cpu}`)
			gotReqMem := JSONPath(t, p, ns, "pod", pod, `{.spec.containers[?(@.name=="tarantool")].resources.requests.memory}`)
			gotLimCPU := JSONPath(t, p, ns, "pod", pod, `{.spec.containers[?(@.name=="tarantool")].resources.limits.cpu}`)
			gotLimMem := JSONPath(t, p, ns, "pod", pod, `{.spec.containers[?(@.name=="tarantool")].resources.limits.memory}`)
			last = fmt.Sprintf("%s req=%s/%s lim=%s/%s", pod, gotReqCPU, gotReqMem, gotLimCPU, gotLimMem)
			if resourceQtyEqual(gotReqCPU, reqCPU) && resourceQtyEqual(gotReqMem, reqMem) &&
				resourceQtyEqual(gotLimCPU, limCPU) && resourceQtyEqual(gotLimMem, limMem) {
				Step(t, "✅ storage resources on %s: req=%s/%s lim=%s/%s", pod, reqCPU, reqMem, limCPU, limMem)
				return
			}
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("storage resources not applied (want req=%s/%s lim=%s/%s; last %s)", reqCPU, reqMem, limCPU, limMem, last)
}

func resourceQtyEqual(got, want string) bool {
	got = strings.TrimSpace(got)
	want = strings.TrimSpace(want)
	if got == "" || want == "" {
		return false
	}
	if got == want {
		return true
	}
	a, err1 := resource.ParseQuantity(got)
	b, err2 := resource.ParseQuantity(want)
	if err1 != nil || err2 != nil {
		return false
	}
	return a.Cmp(b) == 0
}

// TriggerBackupJob creates a one-off Job from the backup CronJob for mode.
func TriggerBackupJob(t *testing.T, p Product, ns, mode string) {
	t.Helper()
	Step(t, "backup trigger mode=%s ns=%s", mode, ns)
	cjs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "cronjob", "-o", "name")
	var cj string
	for _, line := range strings.Split(cjs, "\n") {
		if strings.Contains(line, "backup-"+mode) {
			cj = strings.TrimSpace(line)
			break
		}
	}
	if cj == "" {
		t.Fatalf("no cronjob backup-%s", mode)
	}
	job := fmt.Sprintf("m-%s-%d", mode, time.Now().Unix())
	mustRun(t, kitRoot(), "kubectl", "-n", ns, "create", "job", "--from="+cj, job)

	seen := false
	lastPodPhase := ""
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		jobOut, jobErr := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "job", job, "-o", "name")
		jobExists := jobErr == nil && strings.TrimSpace(jobOut) != ""
		if jobExists {
			seen = true
			succ := JSONPath(t, p, ns, "job", job, `{.status.succeeded}`)
			fail := JSONPath(t, p, ns, "job", job, `{.status.failed}`)
			if succ != "" && succ != "0" {
				Step(t, "✅ backup %s Completed", mode)
				return
			}
			if fail != "" && fail != "0" {
				dumpJobDebug(t, p, ns, job)
				t.Fatalf("backup job %s Failed (mode=%s)", job, mode)
			}
		}

		phase := backupJobPodPhase(t, ns, job)
		if phase != "" {
			seen = true
			lastPodPhase = phase
		}
		switch phase {
		case "Succeeded":
			Step(t, "✅ backup %s Completed (pod)", mode)
			return
		case "Failed":
			dumpJobDebug(t, p, ns, job)
			t.Fatalf("backup job %s pod Failed (mode=%s)", job, mode)
		}

		if !jobExists && seen {
			switch lastPodPhase {
			case "Succeeded":
				Step(t, "✅ backup %s Completed (job GC'd after success)", mode)
				return
			default:
				dumpJobDebug(t, p, ns, job)
				t.Fatalf("backup job %s disappeared (mode=%s lastPod=%q)", job, mode, lastPodPhase)
			}
		}

		if time.Now().Unix()%30 < 5 {
			logs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "logs", "-l", "job-name="+job, "--tail=15")
			if strings.TrimSpace(logs) != "" {
				fmt.Fprintf(os.Stderr, "… [%s] backup %s logs:\n%s\n", t.Name(), job, shortenOut(logs))
			}
		}
		time.Sleep(3 * time.Second)
	}
	dumpJobDebug(t, p, ns, job)
	t.Fatalf("backup job %s timeout (mode=%s lastPod=%q)", job, mode, lastPodPhase)
}

func backupJobPodPhase(t *testing.T, ns, job string) string {
	t.Helper()
	out, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "pods",
		"-l", "job-name="+job, "-o", "jsonpath={.items[0].status.phase}")
	return strings.TrimSpace(out)
}

func dumpJobDebug(t *testing.T, p Product, ns, job string) {
	t.Helper()
	fmt.Fprintf(os.Stderr, "=== dump job %s/%s ===\n", ns, job)
	out, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "describe", "job", job)
	fmt.Fprintln(os.Stderr, out)
	pods, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "pods", "-l", "job-name="+job, "-o", "name")
	for _, pod := range strings.Fields(pods) {
		logs, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "logs", pod, "--tail=200")
		fmt.Fprintf(os.Stderr, "--- logs %s ---\n%s\n", pod, logs)
	}
	members, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "jobs,pods",
		"-l", p.AnnotationDomain+"/job=backup-member", "-o", "wide")
	fmt.Fprintf(os.Stderr, "--- backup-member ---\n%s\n", members)
	ev, _ := runQuiet(t, kitRoot(), "kubectl", "-n", ns, "get", "events", "--field-selector", "involvedObject.name="+job, "--sort-by=.lastTimestamp")
	fmt.Fprintf(os.Stderr, "--- events ---\n%s\n", ev)
}
