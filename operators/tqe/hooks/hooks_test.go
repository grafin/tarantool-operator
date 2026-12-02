package tqe_test

import (
	"testing"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	tqeh "tarantool-operator/operators/tqe/hooks"
)

func TestTQEHooks(t *testing.T) {
	h := tqeh.Hooks{Queues: []tqev1.QueueSpec{{Name: "q1", DeduplicationMode: "keep_latest"}}}
	cfg := h.RolesCfg()
	if cfg["roles.metrics-export"] == nil {
		t.Fatal("metrics-export roles_cfg")
	}
	st, ok := cfg["roles.tqe-storage"].(map[string]any)
	if !ok {
		t.Fatalf("storage cfg: %T", cfg["roles.tqe-storage"])
	}
	queues, ok := st["queues"].([]map[string]any)
	if !ok {
		t.Fatalf("queues: %T", st["queues"])
	}
	if len(queues) != 1 || queues[0]["deduplication_mode"] != "keep_latest" {
		t.Fatal(cfg)
	}
	if !h.BootstrapEnabled() {
		t.Fatal("bootstrap")
	}
	users := h.ExtraUsers()
	if len(users) != 2 || users[0].Name != tqeh.ProducerUser {
		t.Fatalf("%+v", users)
	}
	if (tqeh.Hooks{}).ProductConfigDefaults() != nil {
		t.Fatal("credential roles belong in chart overlay, not empty product defaults")
	}
}
