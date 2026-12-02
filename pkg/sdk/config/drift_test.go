package config

import (
	"bytes"
	"encoding/hex"
	"testing"

	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestConfigContentDigest_stable(t *testing.T) {
	t.Parallel()
	a := configContentDigest([]byte("a: 1\n"))
	b := configContentDigest([]byte("a: 1\n"))
	if a != b {
		t.Fatalf("%q vs %q", a, b)
	}
	if configContentDigest([]byte("a: 2\n")) == a {
		t.Fatal("expected different digest")
	}
}

func TestConfigContentDigest_trimSpaceInvariant(t *testing.T) {
	t.Parallel()
	raw := []byte("  groups: {}\n\t")
	trimmed := bytes.TrimSpace(raw)
	if configContentDigest(raw) != configContentDigest(trimmed) {
		t.Fatal("TrimSpace must normalize before hash")
	}
	if configContentDigest([]byte("")) != configContentDigest([]byte(" \t\n")) {
		t.Fatal("whitespace-only inputs must digest equally")
	}
}

func TestConfigContentDigest_hexFormat(t *testing.T) {
	t.Parallel()
	d := configContentDigest([]byte("x: 1\n"))
	if len(d) != 64 {
		t.Fatalf("len=%d", len(d))
	}
	if _, err := hex.DecodeString(d); err != nil {
		t.Fatalf("hex: %v", err)
	}
}

func TestUsesCentralizedConfigStorage(t *testing.T) {
	t.Parallel()
	h := &cluster.Handle{Config: sdktypes.ConfigDesire{Publish: sdktypes.PublishTarget{Mode: "etcd"}}}
	if !UsesCentralizedConfigStorage(h) {
		t.Fatal()
	}
	h.Config.Publish.Mode = "tarantool"
	if !UsesCentralizedConfigStorage(h) {
		t.Fatal("tarantool mode")
	}
	h.Config.Publish.Mode = " file "
	if UsesCentralizedConfigStorage(h) {
		t.Fatal("file mode with spaces")
	}
	h.Config.Publish.Mode = "file"
	if UsesCentralizedConfigStorage(h) {
		t.Fatal()
	}
	if UsesCentralizedConfigStorage(nil) {
		t.Fatal("nil handle")
	}
}
