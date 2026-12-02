package centralized

import (
	"errors"
	"testing"
	"time"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/driver/dummy"
	"github.com/tarantool/go-storage/v2/locker"
)

func TestPublish_lockHeldByPeer(t *testing.T) {
	drv := dummy.New()
	stor := gostorage.NewStorage(drv)
	c := &Client{prefix: "/app", mode: "etcd", stor: stor}
	ctx := t.Context()

	locks, err := locker.Prefixed("/app", stor.LockerFactory())
	if err != nil {
		t.Fatal(err)
	}
	peer, err := locks.NewLocker(ctx, PublishLockName)
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.TryLock(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Unlock(ctx) }()

	err = c.publishLocked(ctx, []byte("x: 1\n"))
	if !errors.Is(err, ErrPublishLocked) {
		t.Fatalf("want ErrPublishLocked, got %v", err)
	}
}

func TestPublish_lockSerializesWriters(t *testing.T) {
	drv := dummy.New()
	stor := gostorage.NewStorage(drv)
	c := &Client{prefix: "/app", mode: "etcd", stor: stor}
	ctx := t.Context()

	if err := c.publishLocked(ctx, []byte("first\n")); err != nil {
		t.Fatal(err)
	}

	locks, err := locker.Prefixed("/app", stor.LockerFactory())
	if err != nil {
		t.Fatal(err)
	}
	peer, err := locks.NewLocker(ctx, PublishLockName)
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.TryLock(ctx); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- c.publishLocked(ctx, []byte("second\n"))
	}()

	select {
	case err := <-done:
		if !errors.Is(err, ErrPublishLocked) {
			t.Fatalf("expected ErrPublishLocked, got %v", err)
		}
	case <-time.After(50 * time.Millisecond):
		t.Fatal("timed out waiting for publish attempt")
	}
	if err := peer.Unlock(ctx); err != nil {
		t.Fatal(err)
	}
}
