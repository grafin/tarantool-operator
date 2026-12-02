package config

import (
	"strings"
	"testing"
)

func TestConfigPublishFingerprint_StableYAMLHash(t *testing.T) {
	h := fixtureHandle("demo", true, 1, 1, 1, 1)
	fp1 := ConfigPublishFingerprint(h)
	fp2 := ConfigPublishFingerprint(h)
	if fp1 != fp2 {
		t.Fatalf("unstable fingerprint: %q vs %q", fp1, fp2)
	}
	if !strings.HasPrefix(fp1, "goconf:") {
		t.Fatalf("expected goconf hash prefix, got %q", fp1)
	}
	h.Config.Hierarchy.Global = map[string]any{
		"log": map[string]any{"level": "verbose"},
	}
	fp3 := ConfigPublishFingerprint(h)
	if fp3 == fp1 {
		t.Fatal("overlay change should change fingerprint")
	}
}
