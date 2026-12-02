package types_test

import (
	"testing"

	"tarantool-operator/pkg/sdk/platform"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestApplyLifecycleAnnotations(t *testing.T) {
	t.Parallel()
	plat := sdktypes.PlatformSpec{}
	sdktypes.ApplyLifecycleAnnotations(&plat, map[string]string{
		platform.AnnPrimaryUpdateMethod: "recreate",
		platform.AnnMetricsService:      "true",
		platform.AnnServiceMonitor:      "true",
	})
	if plat.PrimaryUpdateMethod != "restart" {
		t.Fatalf("recreate maps to restart: %q", plat.PrimaryUpdateMethod)
	}
	if !plat.ManagedServices.Metrics.Enabled || !plat.ManagedServices.ServiceMonitor.Enabled {
		t.Fatal("observability flags")
	}
}
