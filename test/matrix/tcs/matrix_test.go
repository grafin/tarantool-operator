//go:build matrix

package tcs

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"tarantool-operator/test/matrix/harness"
)

func TestMain(m *testing.M) {
	for _, bin := range []string{"kubectl", "helm", "docker"} {
		if _, err := exec.LookPath(bin); err != nil {
			fmt.Fprintf(os.Stderr, "matrix e2e: missing %s\n", bin)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

func product() harness.Product { return harness.ProductTCS() }

func waitSchedulerDeploy(t *testing.T, ns, release string) {
	t.Helper()
	name := release + "-scheduler"
	harness.Step(t, "wait scheduler Deployment %s/%s", ns, name)
	deadline := time.Now().Add(8 * time.Minute)
	for time.Now().Before(deadline) {
		ready := harness.JSONPath(t, product(), ns, "deployment", name, `{.status.readyReplicas}`)
		desired := harness.JSONPath(t, product(), ns, "deployment", name, `{.spec.replicas}`)
		if ready != "" && desired != "" && ready == desired {
			harness.Step(t, "✅ scheduler Deployment Ready")
			return
		}
		time.Sleep(5 * time.Second)
	}
	t.Fatalf("timeout waiting scheduler Deployment %s/%s", ns, name)
}

func Test_1x1(t *testing.T) {
	harness.Doing(t, "1×1 fresh cluster", "seed + assert control key")
	h := harness.NewHarness(t, product(), "1x1", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")
}

func Test_1x3(t *testing.T) {
	harness.Doing(t, "1×3 cluster", "three storage replicas, seed + assert")
	h := harness.NewHarness(t, product(), "1x3", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01b-1x3.yaml")
	h.Wait(3, 10*time.Minute)
	h.Seed()
	h.Assert("fresh-1x3")
}

func Test_Scale(t *testing.T) {
	harness.Doing(t, "scale path", "1×1 → 2×2")
	h := harness.NewHarness(t, product(), "scale", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	h.Upgrade("02-scale-2x2.yaml")
	h.Wait(4, 10*time.Minute)
	h.Assert("scale-2x2")
}

func Test_Backup(t *testing.T) {
	harness.Doing(t, "backup box 1×1", "seed → backup box only, no restore")
	h := harness.NewHarness(t, product(), "backup", false)
	h.WithMinio()
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	h.Upgrade("10-backup-1x1.yaml")
	h.Wait(1, 5*time.Minute)
	h.Assert("pre-backup-1x1")
	harness.TriggerBackupJob(t, product(), h.NS(), "box")
	h.Assert("post-backup-1x1")
}

func Test_Restore(t *testing.T) {
	harness.Doing(t, "restore box 1×1", "self-contained seed → backup → restore NS")
	h := harness.NewHarness(t, product(), "restore", false)
	h.WithMinio()
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	h.Upgrade("10-backup-1x1.yaml")
	h.Wait(1, 5*time.Minute)
	h.Assert("pre-backup-1x1")
	harness.TriggerBackupJob(t, product(), h.NS(), "box")
	h.Assert("post-backup-1x1")

	h.RestoreTo("box", "1x1", 1, "11-restore-1x1.yaml", "11b-restore-1x1-run.yaml")
}

func Test_TLS(t *testing.T) {
	harness.Doing(t, "TLS-born 1×1", "00-tls on every upgrade, seed + assert")
	h := harness.NewHarness(t, product(), "tls", true)
	h.WithFixtures(h.NS(), true, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("tls-fresh-1x1")
}

func Test_PVCReplace(t *testing.T) {
	harness.Doing(t, "PVC replace", "1×3 + annotate pvc-replace on replica")
	p := product()
	h := harness.NewHarness(t, p, "pvc", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01b-1x3.yaml")
	h.Wait(3, 10*time.Minute)
	h.Seed()
	h.Assert("pre-pvc-1x3")

	rep, err := harness.PickReplica(t, p, h.NS(), h.Release())
	if err != nil {
		t.Fatal(err)
	}
	pvc := "data-" + rep
	uidBefore := harness.JSONPath(t, p, h.NS(), "pvc", pvc, `{.metadata.uid}`)
	h.UpgradeExtra([]string{"15-pvc-replace.yaml"}, p.HelmAnnotSet("pvc-replace", pvc))
	pvcDeadline := time.Now().Add(4 * time.Minute)
	for time.Now().Before(pvcDeadline) {
		ann := harness.JSONPath(t, p, h.NS(), p.CRKind, h.Release(), p.PVCReplaceJSONPath())
		uid := harness.JSONPath(t, p, h.NS(), "pvc", pvc, `{.metadata.uid}`)
		if ann == "" && uid != "" && uid != uidBefore {
			break
		}
		time.Sleep(5 * time.Second)
	}
	h.Wait(3, 7*time.Minute)
	h.Assert("pvc-replace-primary-data")
}

func Test_PodRecovery(t *testing.T) {
	// TCS uses manual failover (manualLeaders / scheduler) — no automatic primary promotion.
	// Only RO replica bounce is safe here; primary kill requires explicit manual failover.
	harness.Doing(t, "pod recovery", "1×3, chaos RO bounce only (manual failover product)")
	p := product()
	h := harness.NewHarness(t, p, "podrec", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01b-1x3.yaml")
	h.Wait(3, 10*time.Minute)
	h.Seed()
	h.Assert("pre-podrec-1x3")

	h.Upgrade("09-pod-recovery.yaml")
	h.Wait(3, 5*time.Minute)
	ro, err := harness.PickReplica(t, p, h.NS(), h.Release())
	if err != nil {
		t.Fatal(err)
	}
	harness.ChaosDeletePod(t, h.NS(), ro)
	h.Wait(3, 7*time.Minute)
	h.Assert("pod-bounce-ro")
}

func Test_FullLifecycle(t *testing.T) {
	harness.Doing(t, "slim full lifecycle", "1×1 → scale 2×2 → scheduler manualLeaders")
	h := harness.NewHarness(t, product(), "full", false)
	h.WithFixtures(h.NS(), false, false)

	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	harness.Doing(t, "scale-out 2×2", "шарды×реплики, ключ жив")
	h.Upgrade("02-scale-2x2.yaml")
	h.Wait(4, 10*time.Minute)
	h.Assert("scale-2x2")

	harness.Doing(t, "scheduler manualLeaders", "enable scheduler addon, wait Deployment Ready")
	h.Upgrade("02-scale-2x2.yaml", "14-scheduler.yaml")
	waitSchedulerDeploy(t, h.NS(), h.Release())
	h.Assert("scheduler-addon")

	harness.Doing(t, "PASS lifecycle", fmt.Sprintf("ns=%s key=%s", h.NS(), h.Key()))
}
