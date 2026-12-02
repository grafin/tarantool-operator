//go:build matrix

package tqe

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

func product() harness.Product { return harness.ProductTQE() }

func waitGRPCAddons(t *testing.T, ns, release string) {
	t.Helper()
	harness.Step(t, "wait gRPC producer/consumer STS ns=%s", ns)
	deadline := time.Now().Add(8 * time.Minute)
	want := []string{
		release + "-tqe-api-producer",
		release + "-tqe-api-consumer-0",
	}
	for time.Now().Before(deadline) {
		ready := 0
		for _, sts := range want {
			r := harness.JSONPath(t, product(), ns, "statefulset", sts, `{.status.readyReplicas}`)
			d := harness.JSONPath(t, product(), ns, "statefulset", sts, `{.spec.replicas}`)
			if r != "" && d != "" && r == d {
				ready++
			}
		}
		if ready == len(want) {
			harness.Step(t, "✅ gRPC STS Ready (%d/%d)", ready, len(want))
			return
		}
		time.Sleep(5 * time.Second)
	}
	t.Fatalf("timeout waiting gRPC STS in %s", ns)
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

func Test_TLS_3x1(t *testing.T) {
	harness.Doing(t, "TLS-born 1x3", "00-tls on every upgrade, three replicas, seed + assert")
	h := harness.NewHarness(t, product(), "tls-3x1", true)
	h.WithFixtures(h.NS(), true, false)
	h.Upgrade("01b-1x3.yaml")
	h.Wait(3, 10*time.Minute)
	h.Seed()
	h.Assert("tls-fresh-1x3")
}

func Test_PVCReplace(t *testing.T) {
	harness.Doing(t, "PVC replace", "1x3 + annotate pvc-replace on replica")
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
	harness.Doing(t, "pod recovery", "1×3, chaos RO (+ RW)")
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

	rw, err := harness.PickPrimary(t, p, h.NS(), h.Release())
	if err != nil {
		t.Fatal(err)
	}
	harness.ChaosDeletePod(t, h.NS(), rw)
	h.Wait(3, 7*time.Minute)
	h.Assert("primary-kill-autofix")
}

func Test_FullLifecycle(t *testing.T) {
	harness.Doing(t, "slim full lifecycle", "1×1 → scale 2×2 → gRPC addons")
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

	harness.Doing(t, "gRPC producer/consumer", "enable grpc addon, wait STS Ready")
	h.Upgrade("02-scale-2x2.yaml", "14-grpc.yaml")
	waitGRPCAddons(t, h.NS(), h.Release())
	h.Assert("grpc-addon")

	harness.Doing(t, "PASS lifecycle", fmt.Sprintf("ns=%s key=%s", h.NS(), h.Key()))
}
