//go:build matrix

package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

func standEnabled() bool {
	return os.Getenv("STAND") == "1" || os.Getenv("VKCS_STAND") == "1"
}

func standStorageClass() string {
	return envOr("STORAGE_CLASS", "lvm-localpv")
}

func standTolKey() string { return envOr("TOL_KEY", "data.vkcs.cloud/nodegroup") }
func standTolVal() string { return envOr("TOL_VAL", "standalone") }

func standMinioHelmSets() []string {
	if !standEnabled() {
		return nil
	}
	key, val := standTolKey(), standTolVal()
	return []string{
		"tolerations[0].key=" + key,
		"tolerations[0].operator=Equal",
		"tolerations[0].value=" + val,
		"tolerations[0].effect=NoSchedule",
	}
}

// StandHelmExtraSet returns helm --set fragments for VKCS stand (SC + tolerations).
func StandHelmExtraSet(p Product) []string {
	if !standEnabled() {
		return nil
	}
	key, val := standTolKey(), standTolVal()
	sc := standStorageClass()
	var out []string
	switch p.Name {
	case "tdb", "tnt":
		out = append(out,
			"storage.persistence.storageClassName="+sc,
			"etcd.persistence.storageClassName="+sc,
			"placement.tolerations[0].key="+key,
			"placement.tolerations[0].operator=Equal",
			"placement.tolerations[0].value="+val,
			"placement.tolerations[0].effect=NoSchedule",
		)
	case "tqe":
		out = append(out,
			"persistence.storage.storageClassName="+sc,
			"persistence.etcd.storageClass="+sc,
			"storage.tolerations[0].key="+key,
			"storage.tolerations[0].operator=Equal",
			"storage.tolerations[0].value="+val,
			"storage.tolerations[0].effect=NoSchedule",
			"router.tolerations[0].key="+key,
			"router.tolerations[0].operator=Equal",
			"router.tolerations[0].value="+val,
			"router.tolerations[0].effect=NoSchedule",
			"etcd.tolerations[0].key="+key,
			"etcd.tolerations[0].operator=Equal",
			"etcd.tolerations[0].value="+val,
			"etcd.tolerations[0].effect=NoSchedule",
		)
	case "tcs":
		out = append(out,
			"persistence.storage.storageClassName="+sc,
			"persistence.etcd.storageClass="+sc,
			"storage.tolerations[0].key="+key,
			"storage.tolerations[0].operator=Equal",
			"storage.tolerations[0].value="+val,
			"storage.tolerations[0].effect=NoSchedule",
			"etcd.tolerations[0].key="+key,
			"etcd.tolerations[0].operator=Equal",
			"etcd.tolerations[0].value="+val,
			"etcd.tolerations[0].effect=NoSchedule",
		)
	}
	if v := os.Getenv("MATRIX_HELM_EXTRA_SET"); v != "" {
		for _, s := range strings.Split(v, ",") {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func standOperatorImageRef(tag string) string {
	if v := os.Getenv("STAND_OPERATOR_IMAGE"); v != "" {
		return v
	}
	return "docker.io/local/stand-operator:" + strings.TrimPrefix(tag, "docker.io/")
}

// LoadOperatorImageToNodes imports a locally built operator image into every node (VKCS).
func LoadOperatorImageToNodes(imageRef string) error {
	if !standEnabled() || os.Getenv("STAND_SKIP_NODE_LOAD") == "1" {
		return nil
	}
	ref := imageRef
	if !strings.Contains(ref, "/") {
		ref = "docker.io/local/" + ref
	}
	// docker.io/local/tdb-operator:tag → tdb-operator for save
	short := ref
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		short = ref[i+1:]
	}
	_ = strings.Split(short, ":")[0] // name prefix for logging

	out, err := cmdOut(kitRoot(), "kubectl", "get", "nodes",
		"-o", "jsonpath={range .items[*]}{.status.addresses[?(@.type==\"InternalIP\")].address}{\"\\n\"}{end}")
	if err != nil {
		return fmt.Errorf("node ips: %w\n%s", err, out)
	}
	var ips []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			ips = append(ips, line)
		}
	}
	if len(ips) == 0 {
		return fmt.Errorf("no node internal IPs")
	}
	if _, err := cmdOut(kitRoot(), "docker", "image", "inspect", ref); err != nil {
		return fmt.Errorf("missing local image %s (build first): %w", ref, err)
	}
	for _, ip := range ips {
		fmt.Printf("+ stand load %s → node %s\n", ref, ip)
		save := exec.Command("docker", "save", ref)
		importCmd := exec.Command("ssh", "-o", "StrictHostKeyChecking=no", "cloud-user@"+ip,
			"sudo", "ctr", "-n", "k8s.io", "images", "import",
			"--base-name", ref, "-")
		importCmd.Stdin, err = save.StdoutPipe()
		if err != nil {
			return err
		}
		save.Stderr = os.Stderr
		importCmd.Stderr = os.Stderr
		if err := importCmd.Start(); err != nil {
			return err
		}
		if err := save.Run(); err != nil {
			return fmt.Errorf("docker save %s: %w", ref, err)
		}
		if err := importCmd.Wait(); err != nil {
			return fmt.Errorf("ctr import on %s: %w", ip, err)
		}
	}
	fmt.Printf("+ OK operator image on %d node(s)\n", len(ips))
	return nil
}

func operatorSAName(p Product) string {
	switch p.Name {
	case "tdb", "tnt":
		return "tdb-operator-controller-manager"
	default:
		return p.Name + "-operator-controller-manager"
	}
}

func operatorDeployName(p Product) string {
	switch p.Name {
	case "tdb", "tnt":
		return "tdb-operator-lifecycle"
	default:
		return p.Name + "-operator"
	}
}

// applyStandSecretRBAC grants the operator SA secrets access in ns without helm upgrade.
func applyStandSecretRBAC(t *testing.T, p Product, ns string) {
	t.Helper()
	opNS := p.OperatorNS
	sa := operatorSAName(p)
	roleName := p.OperatorRelease + "-secrets"
	manifest := fmt.Sprintf(`apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: %s
  namespace: %q
rules:
  - apiGroups: [""]
    resources: [secrets]
    verbs: [get, list, watch, create, update, patch]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: %s
  namespace: %q
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: %s
subjects:
  - kind: ServiceAccount
    name: %q
    namespace: %q
`, roleName, ns, roleName, ns, roleName, sa, opNS)
	cmd := exec.Command("kubectl", "apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	var buf strings.Builder
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	if err := cmd.Run(); err != nil {
		t.Fatalf("apply secret RBAC ns=%s: %v\n%s", ns, err, buf.String())
	}
}

func patchStandSecretNamespaces(t *testing.T, p Product, namespaces map[string]struct{}) {
	t.Helper()
	list := make([]string, 0, len(namespaces))
	for ns := range namespaces {
		list = append(list, ns)
	}
	sort.Strings(list)
	nsCSV := strings.Join(list, ",")
	deploy := operatorDeployName(p)
	out, err := cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "get", "deployment", deploy,
		"-o", "jsonpath={range .spec.template.spec.containers[0].args[*]}{.}{\"\\n\"}{end}")
	if err != nil {
		t.Logf("patch secret-namespaces: get args: %v", err)
		return
	}
	args := strings.Split(strings.TrimSpace(out), "\n")
	if len(args) == 1 && args[0] == "" {
		args = nil
	}
	found := false
	for i, a := range args {
		if strings.HasPrefix(a, "--secret-namespaces=") {
			args[i] = "--secret-namespaces=" + nsCSV
			found = true
			break
		}
	}
	if !found {
		args = append(args, "--secret-namespaces="+nsCSV)
	}
	argsJSON, err := json.Marshal(args)
	if err != nil {
		t.Logf("patch secret-namespaces: marshal args: %v", err)
		return
	}
	patch := fmt.Sprintf(`[{"op":"replace","path":"/spec/template/spec/containers/0/args","value":%s}]`, string(argsJSON))
	out, err = cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "patch", "deployment", deploy,
		"--type=json", "-p", patch)
	if err != nil {
		t.Logf("patch secret-namespaces: %v\n%s", err, out)
	}
}
