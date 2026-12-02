// Package edition registers CE/EE capability wiring (no business logic).
package edition

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"

	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/config/delivery"
	"tarantool-operator/pkg/sdk/runtime/observe"
)

// Edition selects which delivery/observe implementations are registered.
type Edition string

const (
	CE Edition = "ce"
	EE Edition = "ee"
)

// Capabilities is the L6 dependency bundle (Build once, many Deliver, one Apply plan).
type Capabilities struct {
	Observer observe.TopologyObserver
	// Publisher and Drift are resolved per Handle at reconcile time (see config.Reconciler).
	_ struct {
		Publisher delivery.Publisher
	}
}

// EEHooks is Enterprise Edition centralized storage watch + drift (implemented in edition/ee).
type EEHooks interface {
	InitWatchContext(ctx context.Context)
	StorageEvents() chan event.GenericEvent
	StopCluster(namespace, name string)
	EnsureWatches(cluster client.Object, handle *sdkcluster.Handle)
	ReconcileDrift(ctx context.Context, handle *sdkcluster.Handle, patch func(drifted bool, msg string)) error
}

// Registry holds edition-specific capability wiring for the manager process.
type Registry struct {
	Edition Edition
	Caps    Capabilities
	EE      EEHooks
}
