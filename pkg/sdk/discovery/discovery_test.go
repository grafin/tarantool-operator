package discovery

import (
	"context"
	"errors"
	"testing"

	godiscovery "github.com/tarantool/go-discovery"
)

func TestWatcherRun_notConfigured(t *testing.T) {
	t.Parallel()
	if err := (*Watcher)(nil).Run(context.Background()); err == nil {
		t.Fatal("nil watcher")
	}
	if err := (&Watcher{}).Run(context.Background()); err == nil {
		t.Fatal("empty watcher")
	}
}

func TestClusterWatchKey(t *testing.T) {
	t.Parallel()
	if got := ClusterWatchKey("ns", "demo"); got != "ns/demo" {
		t.Fatalf("got %q", got)
	}
}

func TestDefaultIprotoPort(t *testing.T) {
	t.Parallel()
	if DefaultIprotoPort != 3301 {
		t.Fatalf("port=%d", DefaultIprotoPort)
	}
}

func TestEnqueueObserver_skipsOnError(t *testing.T) {
	t.Parallel()
	called := 0
	obs := &enqueueObserver{enqueue: func() { called++ }}
	obs.Observe(nil, errors.New("fail"))
	if called != 0 {
		t.Fatal("must not enqueue on error")
	}
	obs.Observe([]godiscovery.Event{{}}, nil)
	if called != 1 {
		t.Fatalf("called=%d", called)
	}
}
