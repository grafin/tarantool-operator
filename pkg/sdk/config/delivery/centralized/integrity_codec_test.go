package centralized

import (
	"testing"

	"github.com/tarantool/go-storage/v2/hasher"
)

func TestNewClusterConfigCodec_LegacyLayout(t *testing.T) {
	t.Parallel()
	codec, err := NewClusterConfigCodec(IntegrityOptions{})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := codec.FullKeys(ConfigObjectName)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("hash-only keys=%v", keys)
	}
	want := map[string]bool{"/config/all": true, "/hashes/sha256/all": true}
	for _, k := range keys {
		if !want[k] {
			t.Fatalf("unexpected key %q in %v", k, keys)
		}
	}
}

func TestNewClusterConfigCodec_HasherName(t *testing.T) {
	t.Parallel()
	h := hasher.NewSHA256Hasher()
	if h.Name() != "sha256" {
		t.Fatalf("hasher name=%q", h.Name())
	}
}
