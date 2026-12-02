package centralized

import (
	"context"
	"testing"
)

func TestConfigWatchPrefixes(t *testing.T) {
	if ConfigWatchPrefix != "config/" {
		t.Fatalf("watch prefix %q", ConfigWatchPrefix)
	}
	if ConfigRelativeAll != "config/all" {
		t.Fatalf("relative all %q", ConfigRelativeAll)
	}
	if ConfigKeyAll("/app") != "/app/config/all" {
		t.Fatalf("key all %q", ConfigKeyAll("/app"))
	}
}

func TestConfigWatchManager_ensureRequiresEndpoints(t *testing.T) {
	m := NewConfigWatchManager()
	if err := m.Ensure(t.Context(), "ns/demo", Config{Prefix: "/app", Mode: "etcd"}, func() {}); err != nil {
		t.Fatal(err)
	}
	if len(m.runs) != 0 {
		t.Fatalf("expected no watch without endpoints, got %d", len(m.runs))
	}
}

func TestConfigWatchManager_nilSafe(t *testing.T) {
	t.Parallel()
	var m *ConfigWatchManager
	if err := m.Ensure(context.Background(), "k", Config{Prefix: "/p", Mode: "etcd", Endpoints: []string{"127.0.0.1:2379"}}, func() {}); err != nil {
		t.Fatal(err)
	}
	m.Stop("k")
}

func TestConfigWatchManager_invalidMode(t *testing.T) {
	t.Parallel()
	m := NewConfigWatchManager()
	if err := m.Ensure(t.Context(), "k", Config{Prefix: "/p", Mode: "file", Endpoints: []string{"x"}}, func() {}); err != nil {
		t.Fatal(err)
	}
	if len(m.runs) != 0 {
		t.Fatalf("runs=%d", len(m.runs))
	}
}
