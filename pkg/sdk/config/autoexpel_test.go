package config

import (
	"context"
	"strings"
	"testing"

	"tarantool-operator/pkg/sdk/platform"
)

// replication.autoexpel is a record (enabled, by, prefix) in Tarantool 3.
// Once the vshard bootstrap is done the operator turns it on for storages, and
// the rendered config must still pass the schema, or every reconcile fails.
func TestAutoExpel_RendersAsASchemaValidRecordAfterBootstrap(t *testing.T) {
	h := fixtureHandle("demo", true, 1, 1, 1, 1)
	h.Object.SetAnnotations(map[string]string{platform.AnnBootstrapDone: "fp"})

	if err := ValidateConfigYAML(context.Background(), h); err != nil {
		t.Fatalf("config after bootstrap fails the Tarantool schema: %v", err)
	}
	out := renderConfigYAML(h)
	for _, want := range []string{"autoexpel:", "enabled: true", "by: prefix", "prefix: storages-"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestAutoExpel_OffBeforeBootstrap(t *testing.T) {
	h := fixtureHandle("demo", true, 1, 1, 1, 1)
	if out := renderConfigYAML(h); strings.Contains(out, "autoexpel") {
		t.Fatalf("autoexpel must wait for the bootstrap:\n%s", out)
	}
}
