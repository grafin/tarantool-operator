package tcs_test

import (
	"testing"

	tcsh "tarantool-operator/operators/tcs/hooks"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestTCSHooks(t *testing.T) {
	h := tcsh.Hooks{}
	if h.BootstrapEnabled() {
		t.Fatal("bootstrap must be off")
	}
	if got := h.ShardingRoles(sdktypes.GroupStorages); got != nil {
		t.Fatalf("sharding must be nil, got %v", got)
	}
	cfgRoles := h.RolesCfg()
	if cfgRoles["app/aggregator_role"] == nil || cfgRoles["roles.metrics-export"] == nil {
		t.Fatal("default aggregator schema / metrics-export")
	}
	if len(h.ExtraUsers()) == 0 || h.ExtraUsers()[0].Name != tcsh.ReplicatorUser {
		t.Fatal(h.ExtraUsers())
	}
	if (tcsh.Hooks{}).ProductConfigDefaults() != nil {
		t.Fatal("defaults live in chart config.global")
	}
}
