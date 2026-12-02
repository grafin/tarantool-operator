package centralized

import (
	"errors"
	"testing"
	"time"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/driver/dummy"
	"github.com/tarantool/go-storage/v2/locker"
)

func TestPublisherWithIntegrity_PublishAndRead(t *testing.T) {
	drv := dummy.New()
	stor := gostorage.NewStorage(drv)
	c := &Client{prefix: "/app", mode: modeEtcd, stor: stor}
	codec, err := NewClusterConfigCodec(IntegrityOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pub := &PublisherWithIntegrity{Client: c, codec: codec}
	ctx := t.Context()
	yaml := []byte("groups: {}\n")
	if err := pub.publishLocked(ctx, yaml); err != nil {
		t.Fatal(err)
	}
	reader := &Reader{Client: c, codec: codec}
	got, err := reader.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(yaml) {
		t.Fatalf("read=%q want=%q", got, yaml)
	}
}

func TestPublisherWithIntegrity_lockHeldByPeer(t *testing.T) {
	drv := dummy.New()
	stor := gostorage.NewStorage(drv)
	c := &Client{prefix: "/app", mode: modeEtcd, stor: stor}
	codec, err := NewClusterConfigCodec(IntegrityOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pub := &PublisherWithIntegrity{Client: c, codec: codec}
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

	err = pub.publishLocked(ctx, []byte("x: 1\n"))
	if !errors.Is(err, ErrPublishLocked) {
		t.Fatalf("want ErrPublishLocked, got %v", err)
	}
}

func TestPublisherWithIntegrity_PublishSerializesWriters(t *testing.T) {
	drv := dummy.New()
	stor := gostorage.NewStorage(drv)
	c := &Client{prefix: "/app", mode: modeEtcd, stor: stor}
	codec, err := NewClusterConfigCodec(IntegrityOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pub := &PublisherWithIntegrity{Client: c, codec: codec}
	ctx := t.Context()

	if err := pub.publishLocked(ctx, []byte("first\n")); err != nil {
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
		done <- pub.publishLocked(ctx, []byte("second\n"))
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
