//go:build matrix

package harness

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const busyboxBase = "busybox:1.36"

var (
	sharedSetupMu   sync.Mutex
	sharedSetupOnce = map[string]*sync.Once{}
	sharedSetupErr  = map[string]error{}
)

func kubeContext() string {
	if v := os.Getenv("KUBE_CONTEXT"); v != "" {
		return v
	}
	return "docker-desktop"
}

func cmdOut(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.String(), err
}

func dockerLoginIfSet(host, user, pass string) error {
	if user == "" || pass == "" {
		return nil
	}
	cmd := exec.Command("docker", "login", host, "-u", user, "--password-stdin")
	cmd.Stdin = strings.NewReader(pass)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker login %s: %w\n%s", host, err, buf.String())
	}
	return nil
}

func matrixGOARCH() string {
	if v := os.Getenv("MATRIX_GOARCH"); v != "" {
		return v
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "amd64"
}

func matrixPlatform() string {
	if v := os.Getenv("MATRIX_PLATFORM"); v != "" {
		return v
	}
	return "linux/" + matrixGOARCH()
}

func pullPlatform() string {
	if v := os.Getenv("MATRIX_PULL_PLATFORM"); v != "" {
		return v
	}
	// Corp images (jobs, etcd, app) are amd64; Docker Desktop runs them via emulation.
	if matrixGOARCH() == "arm64" {
		return "linux/amd64"
	}
	return matrixPlatform()
}

func scaleTimeout(d time.Duration) time.Duration {
	if v := os.Getenv("MATRIX_WAIT_MULT"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			return time.Duration(float64(d) * f)
		}
	}
	if matrixGOARCH() == "arm64" {
		return time.Duration(float64(d) * 1.5)
	}
	return d
}

func operatorImageBase(p Product) string {
	if v := os.Getenv("MATRIX_OPERATOR_BASE"); v != "" {
		return v
	}
	// Arm64 Mac/desktop: corp operator bases are amd64-only. Busybox has `cp`,
	// which install-tdb-im init requires (distroless does not).
	if matrixGOARCH() == "arm64" {
		return busyboxBase
	}
	return p.OperatorImage
}

func ensureImage(ref string) error {
	if _, err := cmdOut(kitRoot(), "docker", "image", "inspect", ref); err == nil {
		fmt.Printf("+ already local: %s\n", ref)
		return nil
	}
	platform := pullPlatform()
	fmt.Printf("+ docker pull %s (platform=%s)\n", ref, platform)
	out, err := cmdOut(kitRoot(), "docker", "pull", "--platform", platform, ref)
	if err != nil {
		return fmt.Errorf("docker pull %s: %w\n%s", ref, err, out)
	}
	return nil
}

func warnIfAppMissing(ref string) {
	if _, err := cmdOut(kitRoot(), "docker", "image", "inspect", ref); err != nil {
		fmt.Printf("! warning: app image not present locally: %s\n", ref)
	}
}

func shouldSkipAppPull(p Product) bool {
	if os.Getenv("SKIP_APP_PULL") == "1" {
		return true
	}
	// Local image name without registry (e.g. tarantool-queue:dev).
	return !strings.Contains(p.AppImageRepo, "/")
}

func ensureAppImage(p Product) error {
	appImage := p.AppImageRepo + ":" + p.AppTag
	if p.Name == "tdb" {
		if v := envOr("APP_IMAGE", ""); v != "" {
			appImage = v
		}
	}
	if shouldSkipAppPull(p) {
		fmt.Printf("+ skip app pull: %s (SKIP_APP_PULL or local repo)\n", appImage)
		warnIfAppMissing(appImage)
		return nil
	}
	if _, err := cmdOut(kitRoot(), "docker", "image", "inspect", appImage); err == nil {
		fmt.Printf("+ already local: %s\n", appImage)
		return nil
	}
	return ensureImage(appImage)
}

func ensureImageOptional(ref string) error {
	if os.Getenv("SKIP_APP_PULL") != "1" {
		return ensureImage(ref)
	}
	if _, err := cmdOut(kitRoot(), "docker", "image", "inspect", ref); err == nil {
		fmt.Printf("+ already local: %s\n", ref)
		return nil
	}
	fmt.Printf("+ skip pull: %s (SKIP_APP_PULL)\n", ref)
	warnIfAppMissing(ref)
	return nil
}

func pullImages(p Product) error {
	if err := dockerLoginIfSet(registry, os.Getenv("REGISTRY_USER"), os.Getenv("REGISTRY_PASSWORD")); err != nil {
		return err
	}
	appUser := envOr("APP_REGISTRY_USER", os.Getenv("REGISTRY_USER"))
	appPass := envOr("APP_REGISTRY_PASSWORD", os.Getenv("REGISTRY_PASSWORD"))
	if err := dockerLoginIfSet(appRegistry, appUser, appPass); err != nil {
		return err
	}
	if err := ensureAppImage(p); err != nil {
		return err
	}
	refs := []string{p.JobsImage, etcdImage}
	if matrixGOARCH() == "arm64" && os.Getenv("USE_LOCAL_OPERATOR") != "0" {
		refs = append([]string{busyboxBase}, refs...)
	} else {
		refs = append([]string{p.OperatorImage}, refs...)
	}
	for _, ref := range refs {
		if err := ensureImageOptional(ref); err != nil {
			return err
		}
	}
	return nil
}

func localOperatorTag(p Product) string {
	envKey := strings.ToUpper(p.Name) + "_LOCAL_OPERATOR_TAG"
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	if v := os.Getenv("LOCAL_OPERATOR_TAG"); v != "" {
		return v
	}
	return fmt.Sprintf("%s-operator:local-%s", p.Name, time.Now().Format("150405"))
}

func platformCRDsInstalled() bool {
	out, err := cmdOut(kitRoot(), "kubectl", "get", "crd", "ttclusters.tarantool.example.org", "-o", "name")
	return err == nil && strings.TrimSpace(out) != ""
}

func applyOperatorProductCRDs(p Product) error {
	crdDir := filepath.Join(kitRoot(), p.OperatorChart, "files/crds")
	entries, err := os.ReadDir(crdDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		if strings.HasPrefix(e.Name(), "tt") {
			continue
		}
		path := filepath.Join(crdDir, e.Name())
		fmt.Printf("+ kubectl apply product CRD %s\n", e.Name())
		out, err := cmdOut(kitRoot(), "kubectl", "apply", "--server-side", "--force-conflicts", "-f", path)
		if err != nil {
			return fmt.Errorf("apply %s: %w\n%s", e.Name(), err, out)
		}
	}
	return nil
}

func rebuildAndInstallOperator(p Product) error {
	needLocal := os.Getenv("USE_LOCAL_OPERATOR") != "0"
	tag := localOperatorTag(p)
	_ = os.Setenv("LOCAL_OPERATOR_TAG", tag)

	skipChartCRDs := platformCRDsInstalled()
	if standEnabled() && os.Getenv("STAND_SKIP_OPERATOR_HELM") == "1" {
		if skipChartCRDs {
			fmt.Printf("+ platform TT CRDs present — apply %s product CRDs only\n", p.Name)
			if err := applyOperatorProductCRDs(p); err != nil {
				return err
			}
		}
		fmt.Printf("+ stand skip operator helm (%s) — verify rollout\n", p.Name)
		if out, err := cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "rollout", "status", "deploy", "--timeout=120s"); err != nil {
			return fmt.Errorf("operator not ready in %s: %w\n%s", p.OperatorNS, err, out)
		}
		if p.WebhookEnabled {
			if out, err := cmdOut(kitRoot(), "kubectl", "get", "validatingwebhookconfiguration", p.WebhookValidate); err != nil {
				return fmt.Errorf("webhook validate missing: %w\n%s", err, out)
			}
		}
		fmt.Printf("+ OK: %s operator (preinstalled)\n", p.Name)
		return nil
	}

	if os.Getenv("STAND_USE_PREBUILT") == "1" {
		tag = envOr("STAND_OPERATOR_IMAGE", fmt.Sprintf("docker.io/local/%s-operator:%s", p.Name, envOr("LOCAL_OPERATOR_TAG", "cookbook-test")))
		fmt.Printf("+ stand prebuilt operator image %s\n", tag)
	} else if needLocal {
		tmp, err := os.MkdirTemp("", p.Name+"-matrix-op-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)

		goarch := matrixGOARCH()
		platform := matrixPlatform()
		fmt.Printf("+ build linux/%s %s operator bins\n", goarch, p.Name)
		env := append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+goarch)
		for _, bin := range p.ManagerBins {
			cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(tmp, bin.Out), bin.Pkg)
			cmd.Dir = kitRoot()
			cmd.Env = env
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("go build %s: %w", bin.Pkg, err)
			}
		}

		var df strings.Builder
		fmt.Fprintf(&df, "FROM %s\n", operatorImageBase(p))
		for _, bin := range p.ManagerBins {
			dest := bin.Out
			if !strings.HasPrefix(dest, "/") {
				dest = "/" + dest
			}
			fmt.Fprintf(&df, "COPY %s %s\n", bin.Out, dest)
		}
		for _, extra := range p.ExtraDockerCopy {
			fmt.Fprintf(&df, "COPY %s /%s\n", extra, extra)
		}
		fmt.Fprintf(&df, "USER 65532:65532\nENTRYPOINT [\"%s\"]\n", p.Entrypoint)

		if err := os.WriteFile(filepath.Join(tmp, "Dockerfile"), []byte(df.String()), 0o644); err != nil {
			return err
		}
		fmt.Printf("+ docker build %s (%s, no provenance)\n", tag, platform)
		out, err := cmdOut(tmp, "docker", "build",
			"--platform", platform,
			"--provenance=false", "--sbom=false",
			"--pull=false",
			"-t", tag, ".")
		if err != nil {
			return fmt.Errorf("docker build: %w\n%s", err, out)
		}
	} else {
		tag = p.OperatorImage
	}

	if standEnabled() && needLocal {
		if err := LoadOperatorImageToNodes(tag); err != nil {
			return err
		}
	}

	for _, wh := range []string{p.WebhookValidate, p.WebhookMutate} {
		if wh == "" {
			continue
		}
		for _, kind := range []string{"validatingwebhookconfiguration", "mutatingwebhookconfiguration"} {
			_, _ = cmdOut(kitRoot(), "kubectl", "delete", kind, wh, "--ignore-not-found")
		}
	}
	// Legacy tdb webhook names.
	for _, args := range [][]string{
		{"delete", "validatingwebhookconfiguration", "tdb-operator-validating", "--ignore-not-found"},
		{"delete", "mutatingwebhookconfiguration", "tdb-operator-mutating", "--ignore-not-found"},
	} {
		_, _ = cmdOut(kitRoot(), "kubectl", args...)
	}

	if st, _ := cmdOut(kitRoot(), "helm", "-n", p.OperatorNS, "status", p.OperatorRelease); strings.Contains(st, "STATUS: pending-") {
		fmt.Println("+ helm operator pending — rollback")
		_, _ = cmdOut(kitRoot(), "helm", "-n", p.OperatorNS, "rollback", p.OperatorRelease, "0", "--wait", "--timeout", "3m")
	}

	whPort := envOr("WEBHOOK_PORT", "9443")
	opEdition := OperatorEdition()
	// In stand runs CRDs are pre-applied once for all products; chart CRD install
	// then races on ownership metadata (especially for tdb-op on repeated runs).
	skipChartCRDs := platformCRDsInstalled()
	if skipChartCRDs {
		fmt.Printf("+ platform TT CRDs present — apply %s product CRDs only\n", p.Name)
		if err := applyOperatorProductCRDs(p); err != nil {
			return err
		}
	}
	var values string
	pullPolicy := "IfNotPresent"
	if standEnabled() && (needLocal || os.Getenv("STAND_USE_PREBUILT") == "1") {
		pullPolicy = "Never"
	}
	opTol := ""
	if standEnabled() {
		key, val := standTolKey(), standTolVal()
		opTol = fmt.Sprintf(`
tolerations:
  - key: %s
    operator: Equal
    value: %s
    effect: NoSchedule
`, key, val)
	}
	switch p.Name {
	case "tdb":
		values = fmt.Sprintf(`
image:
  full: %s
  pullPolicy: %s
jobsImage:
  full: %s
  pullPolicy: IfNotPresent
reconcileMode: cntdb
edition: %s
leaderElect: true
rbac:
  secretNamespaces: []
metrics:
  service:
    enabled: true
resources:
  limits:
    cpu: 500m
    memory: 256Mi
  requests:
    cpu: 50m
    memory: 64Mi
webhook:
  enabled: %t
  port: %s
%s`, tag, pullPolicy, p.JobsImage, opEdition, p.WebhookEnabled, whPort, opTol)
		if skipChartCRDs {
			values += "crds:\n  install: false\n"
		}
	default:
		values = fmt.Sprintf(`
image:
  full: %s
  pullPolicy: %s
jobsImage:
  full: %s
  pullPolicy: IfNotPresent
edition: %s
leaderElect: true
resources:
  limits:
    cpu: 500m
    memory: 512Mi
  requests:
    cpu: 50m
    memory: 128Mi
webhook:
  enabled: %t
  port: %s
%s`, tag, pullPolicy, p.JobsImage, opEdition, p.WebhookEnabled, whPort, opTol)
		if skipChartCRDs {
			values += "crds:\n  install: false\n"
		}
	}

	vf := filepath.Join(os.TempDir(), fmt.Sprintf("%s-matrix-op-%d.yaml", p.Name, time.Now().UnixNano()))
	if err := os.WriteFile(vf, []byte(values), 0o644); err != nil {
		return err
	}
	defer os.Remove(vf)

	fmt.Printf("+ helm upgrade %s operator image=%s webhook=:%s\n", p.Name, tag, whPort)
	out, err := cmdOut(kitRoot(), "helm", "upgrade", "--install", p.OperatorRelease,
		filepath.Join(kitRoot(), p.OperatorChart),
		"-n", p.OperatorNS, "--create-namespace",
		"-f", vf,
		"--wait", "--timeout", "10m",
	)
	if err != nil {
		return fmt.Errorf("helm operator: %w\n%s", err, out)
	}
	_, _ = cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "rollout", "restart", "deploy", "-l", p.OperatorDeploySelector)
	if out, err := cmdOut(kitRoot(), "kubectl", "-n", p.OperatorNS, "rollout", "status", "deploy", "--timeout=180s"); err != nil {
		return fmt.Errorf("rollout: %w\n%s", err, out)
	}
	if p.WebhookEnabled {
		if out, err := cmdOut(kitRoot(), "kubectl", "get", "validatingwebhookconfiguration", p.WebhookValidate); err != nil {
			return fmt.Errorf("webhook validate missing: %w\n%s", err, out)
		}
		if out, err := cmdOut(kitRoot(), "kubectl", "get", "mutatingwebhookconfiguration", p.WebhookMutate); err != nil {
			return fmt.Errorf("webhook mutate missing: %w\n%s", err, out)
		}
	}
	fmt.Printf("+ OK: %s operator %s\n", p.Name, tag)
	return nil
}

func doSharedSetup(p Product) error {
	fmt.Printf("+ kubectl context %s\n", kubeContext())
	if out, err := cmdOut(kitRoot(), "kubectl", "config", "use-context", kubeContext()); err != nil {
		return fmt.Errorf("use-context: %w\n%s", err, out)
	}
	fmt.Printf("==> shared (%s): pull images\n", p.Name)
	if err := pullImages(p); err != nil {
		return err
	}
	fmt.Printf("==> shared (%s): rebuild operator + helm install\n", p.Name)
	return rebuildAndInstallOperator(p)
}

func sharedSetup(p Product) error {
	sharedSetupMu.Lock()
	once, ok := sharedSetupOnce[p.Name]
	if !ok {
		once = &sync.Once{}
		sharedSetupOnce[p.Name] = once
	}
	sharedSetupMu.Unlock()

	var err error
	once.Do(func() {
		err = doSharedSetup(p)
		sharedSetupMu.Lock()
		sharedSetupErr[p.Name] = err
		sharedSetupMu.Unlock()
	})

	sharedSetupMu.Lock()
	defer sharedSetupMu.Unlock()
	if e, ok := sharedSetupErr[p.Name]; ok && e != nil {
		return e
	}
	return err
}
