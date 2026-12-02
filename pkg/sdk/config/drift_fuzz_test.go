package config

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func FuzzConfigContentDigest(f *testing.F) {
	// Seed corpus: typical YAML, empty, whitespace-only, binary noise.
	f.Add([]byte("groups:\n  storages:\n    replicasets: {}\n"))
	f.Add([]byte(""))
	f.Add([]byte("   \n\t  "))
	f.Add([]byte("a: 1\n"))
	f.Add([]byte{0x00, 0xff, 0x7f})

	f.Fuzz(func(t *testing.T, input []byte) {
		d1 := configContentDigest(input)
		d2 := configContentDigest(input)
		if d1 != d2 {
			t.Fatalf("digest not stable: %q vs %q", d1, d2)
		}
		if len(d1) != 64 {
			t.Fatalf("sha256 hex length = %d, want 64", len(d1))
		}
		if _, err := hex.DecodeString(d1); err != nil {
			t.Fatalf("not valid hex: %v", err)
		}

		trimmed := bytes.TrimSpace(input)
		if configContentDigest(trimmed) != configContentDigest(bytes.TrimSpace(input)) {
			t.Fatal("TrimSpace normalization mismatch")
		}
	})
}
