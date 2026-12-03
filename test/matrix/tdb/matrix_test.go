//go:build matrix

package tdb

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func product() harness.Product { return harness.ProductTarantool() }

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
	harness.Doing(t, "scale path", "1×1 → HA 2×2 → scale 3×2")
	h := harness.NewHarness(t, product(), "scale", false)
	h.WithFixtures(h.NS(), false, false)
	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	h.Upgrade("02-ha-2x2.yaml")
	h.Wait(4, 10*time.Minute)
	h.Assert("HA-2x2")

	h.Upgrade("03-scale-3x2.yaml")
	h.Wait(6, 15*time.Minute)
	h.Assert("scale-rebalance")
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

	h.RestoreTo("box", "1x1", 1, "11-restore-box-1x1.yaml", "11b-restore-box-1x1-run.yaml")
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
	harness.Doing(t, "pod recovery", "1×3 + podRecovery, chaos RO (+ RW)")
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
	harness.Doing(t, "slim full lifecycle", "HA/scale/pause/config/image/resources/users/webhook/extrepl")
	p := product()
	h := harness.NewHarness(t, p, "full", false)
	h.WithMinio()
	h.WithFixtures(h.NS(), false, false)

	mode := "plain"

	h.Upgrade("01-fresh.yaml")
	h.Wait(1, 8*time.Minute)
	h.Seed()
	h.Assert("fresh-1x1")

	harness.Doing(t, mode+": HA 2×2", "шарды×реплики, ключ жив")
	h.Upgrade("02-ha-2x2.yaml")
	h.Wait(4, 10*time.Minute)
	h.Assert("HA-2x2")

	harness.Doing(t, mode+": scale-out 3×2 + rebalance", "данные должны пережить перебалансировку")
	h.Upgrade("03-scale-3x2.yaml")
	h.Wait(6, 15*time.Minute)
	h.Assert("scale-rebalance")

	harness.Doing(t, mode+": STS cutover", "нет storage StatefulSet — ключ жив")
	harness.AssertNoStorageSTS(t, p, h.NS(), h.Release())
	h.Assert("STS")

	harness.Doing(t, mode+": pause reconcile", "оператор на паузе, данные на месте")
	h.Upgrade("03-scale-3x2.yaml", "07-pause.yaml")
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if harness.JSONPath(t, p, h.NS(), p.CRKind, h.Release(), `{.status.phase}`) == "ReconcilePaused" {
			break
		}
		time.Sleep(3 * time.Second)
	}
	if harness.JSONPath(t, p, h.NS(), p.CRKind, h.Release(), `{.status.phase}`) != "ReconcilePaused" {
		t.Fatal("pause: not ReconcilePaused")
	}
	harness.Step(t, "✅ pause: ReconcilePaused")
	h.Assert("pause")

	harness.Doing(t, mode+": unpause", "снова Running")
	h.Upgrade("03-scale-3x2.yaml", "08-unpause.yaml")
	h.Wait(6, 5*time.Minute)
	h.Assert("unpause")

	harness.Doing(t, mode+": upgrade config", "конфиг без потери ключа")
	h.Upgrade("04-upgrade-config.yaml")
	h.Wait(6, 5*time.Minute)
	h.Assert("upgrade-config")

	harness.Doing(t, mode+": image re-apply (prod APP_TAG)", "данные живы")
	h.Upgrade("05-image-prod.yaml")
	h.Wait(6, 10*time.Minute)
	h.Assert("image-upgrade")

	harness.Doing(t, mode+": resources ↑", "storage CPU/RAM up → recreate pods, ключ жив")
	h.Upgrade("03-scale-3x2.yaml", "17-resources-up.yaml")
	h.Wait(6, 7*time.Minute)
	harness.AssertStorageResources(t, p, h.NS(), "100m", "192Mi", "300m", "384Mi")
	h.Assert("resources-up")

	harness.Doing(t, mode+": resources ↓", "storage CPU/RAM down → recreate, ключ жив")
	h.Upgrade("03-scale-3x2.yaml", "18-resources-down.yaml")
	h.Wait(6, 7*time.Minute)
	harness.AssertStorageResources(t, p, h.NS(), "50m", "128Mi", "200m", "256Mi")
	h.Assert("resources-down")

	harness.Doing(t, mode+": users / credentials", "credentials.users не стирает данные")
	h.Upgrade("06-users.yaml")
	h.Wait(6, 5*time.Minute)
	h.Assert("users")

	harness.Doing(t, mode+": admission webhook negative", "replicaCount=0 → deny")
	out, err := harness.Run(t, harness.KitRoot(), "kubectl", "-n", h.NS(), "patch", p.CRKind, h.Release(),
		"--type", "json",
		"-p", `[{"op":"replace","path":"/spec/tarantool/storage/replicaCount","value":0}]`)
	combined := out
	if err != nil {
		combined += "\n" + err.Error()
	}
	low := strings.ToLower(combined)
	if !strings.Contains(low, "denied") && !strings.Contains(combined, "must be >= 1") && !strings.Contains(combined, "RF") {
		t.Fatalf("webhook: expected denial, got: %s", combined)
	}
	harness.Step(t, "✅ webhook: rejected invalid replicaCount=0")
	h.Assert("webhook")

	harness.Doing(t, mode+": external replication", "peer NS + config.groups.external")
	peerNS := h.PeerNS()
	h.PrepareNS(peerNS)
	h.WithFixtures(peerNS, h.TLS(), false)
	h.UpgradePeer("13-peer.yaml")
	h.WaitInNS(peerNS, "peer", 1, 8*time.Minute)
	ep := fmt.Sprintf("peer-storage-0-0.peer-storage-0.%s.svc:3301", peerNS)
	peerCfg := filepath.Join(t.TempDir(), "extrepl-peer-config.yaml")
	if err := os.WriteFile(peerCfg, []byte(fmt.Sprintf(`config:
  groups:
    external:
      replicasets:
        replicaset-external-0:
          instances:
            peer-0:
              iproto:
                advertise:
                  client: %s
                listen:
                  - uri: %s
`, ep, ep)), 0o600); err != nil {
		t.Fatal(err)
	}
	h.UpgradeExtra([]string{"14-extrepl.yaml", peerCfg})
	h.WaitInNS(h.NS(), h.Release(), 1, 6*time.Minute)
	harness.Step(t, "✅ extrepl config overlay applied")
	h.Assert("extrepl")

	harness.Doing(t, "PASS "+mode+" lifecycle", fmt.Sprintf("ns=%s key=%s", h.NS(), h.Key()))
}
