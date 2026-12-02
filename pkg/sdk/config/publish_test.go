package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// Merged from publish_quote_test.go
func TestRenderTCMYAMLWithPassword_EscapesQuotes(t *testing.T) {
	t.Parallel()
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	pass := `/vKv/"M8cERZ|et~` // #nosec G101 -- test fixture password
	raw, err := RenderTCMYAMLWithPassword(h, pass)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("yaml invalid after inject: %v\n%s", err, raw)
	}
	sec, ok := parsed["security"].(map[string]any)
	if !ok {
		t.Fatal("security missing")
	}
	if sec["bootstrap-password"] != pass {
		t.Fatalf("password=%v", sec["bootstrap-password"])
	}
}
