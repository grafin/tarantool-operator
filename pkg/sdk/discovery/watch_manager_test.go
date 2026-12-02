package discovery

import (
	"context"
	"testing"
)

func TestWatchManager_nilSafe(t *testing.T) {
	t.Parallel()
	var m *WatchManager
	if err := m.Ensure(context.Background(), "k", EtcdWatchConfig{Prefix: "/p", Endpoints: []string{"127.0.0.1:2379"}}, func() {}); err != nil {
		t.Fatal(err)
	}
	m.Stop("k")
}

func TestWatchManager_ensureRequiresPrefixAndEndpoints(t *testing.T) {
	t.Parallel()
	m := NewWatchManager()
	if err := m.Ensure(t.Context(), "ns/demo", EtcdWatchConfig{}, func() {}); err != nil {
		t.Fatal(err)
	}
	if len(m.runs) != 0 {
		t.Fatalf("runs=%d", len(m.runs))
	}
	if err := m.Ensure(t.Context(), "ns/demo", EtcdWatchConfig{Prefix: "  "}, func() {}); err != nil {
		t.Fatal(err)
	}
	if len(m.runs) != 0 {
		t.Fatalf("runs=%d", len(m.runs))
	}
}

func TestWatchManager_stopMissing(t *testing.T) {
	t.Parallel()
	m := NewWatchManager()
	m.Stop("missing")
}
