package wiring

import "testing"

func TestTtCluster(t *testing.T) {
	w := TtCluster()
	if w.BuildCluster == nil || w.BuildAddons == nil {
		t.Fatal("missing cluster wiring funcs")
	}
	if len(w.ExtraWatches) != 2 {
		t.Fatalf("extra watches: got %d want 2", len(w.ExtraWatches))
	}
}

func TestTtReplicaset(t *testing.T) {
	w := TtReplicaset()
	if w.Build == nil {
		t.Fatal("missing replicaset wiring func")
	}
}
