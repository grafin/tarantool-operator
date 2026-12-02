package metrics_test

import (
	"testing"
	"time"

	"tarantool-operator/pkg/sdk/metrics"
)

func TestSetClusterPhase(t *testing.T) {
	t.Parallel()
	metrics.SetClusterPhase("ns", "demo", "Running", "cntdb")
	metrics.SetClusterPhase("ns", "demo", "Rebalancing", "cntdb")
	metrics.SetClusterPhase("ns", "demo", "", "cntdb")
}

func TestObserveHelpers(t *testing.T) {
	t.Parallel()
	metrics.ObservePrimaryFlip()
	metrics.ObserveReconcile("cntdb", "ready", time.Millisecond)
	metrics.ObserveOperation("", "")
	metrics.ObserveOperation("Bootstrap", "Succeeded")
	metrics.ObservePodRecreate("")
	metrics.ObservePodRecreate("trust-bundle")
	metrics.SetClusterPhase("ns", "a", "Running", "cntdb")
	metrics.SetClusterPhase("ns", "a", "Running", "cntdb") // same phase refresh
	metrics.SetClusterPhase("ns", "b", "Failed", "status")
	metrics.SetClusterPhase("ns", "a", "", "cntdb")
	metrics.SetClusterPhase("ns", "b", "", "status")
}

func TestSetClusterPhase_modeChange(t *testing.T) {
	t.Parallel()
	metrics.SetClusterPhase("ns", "mode", "Running", "cntdb")
	metrics.SetClusterPhase("ns", "mode", "Running", "status")
	metrics.SetClusterPhase("ns", "mode", "", "status")
}

func TestObserveReconcile_zeroDuration(t *testing.T) {
	t.Parallel()
	metrics.ObserveReconcile("cntdb", "error", 0)
}
