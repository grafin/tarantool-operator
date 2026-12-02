package config_test

import (
	"testing"

	"tarantool-operator/pkg/sdk/config"
)

func TestSetKnobPath_nested(t *testing.T) {
	root := map[string]any{}
	config.SetKnobPath(root, "memtx/memory", int64(1<<30))
	memtx, ok := root["memtx"].(map[string]any)
	if !ok || memtx["memory"] != int64(1<<30) {
		t.Fatalf("nested path: %+v", root)
	}
}
