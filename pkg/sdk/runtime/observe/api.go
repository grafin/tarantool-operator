// Package observe defines L8 topology observation contracts (static vs go-discovery).
package observe

import (
	"context"

	godiscovery "github.com/tarantool/go-discovery"

	"tarantool-operator/pkg/sdk/cluster"
)

// Snapshot is a point-in-time view of cluster instances for config collectors.
type Snapshot struct {
	Instances []godiscovery.Instance
}

// TopologyObserver supplies topology snapshots and optional watch-driven enqueue (EE).
type TopologyObserver interface {
	Snapshot(ctx context.Context, h *cluster.Handle) (Snapshot, error)
	EnsureWatch(ctx context.Context, clusterID string, enqueue func()) error
}
