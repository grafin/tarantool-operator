// Package ee holds Enterprise Edition wiring hooks (centralized config watch + drift).
package ee

import (
	"context"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/log"

	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	sdkconfig "tarantool-operator/pkg/sdk/config"
	deliverycentralized "tarantool-operator/pkg/sdk/config/delivery/centralized"
	sdkdiscovery "tarantool-operator/pkg/sdk/discovery"
)

// Hooks manages EE centralized storage watches and drift checks for L4 controllers.
type Hooks struct {
	Client client.Client

	etcdWatches   *sdkdiscovery.WatchManager
	driftWatches  *deliverycentralized.ConfigWatchManager
	watchCtx      context.Context
	storageEvents chan event.GenericEvent
}

// NewHooks constructs EE watch managers (call InitWatchContext before EnsureWatches).
func NewHooks(c client.Client) *Hooks {
	return &Hooks{
		Client:        c,
		etcdWatches:   sdkdiscovery.NewWatchManager(),
		driftWatches:  deliverycentralized.NewConfigWatchManager(),
		storageEvents: make(chan event.GenericEvent, 64),
	}
}

// InitWatchContext stores the manager lifetime context for background watches.
func (h *Hooks) InitWatchContext(ctx context.Context) {
	if h != nil {
		h.watchCtx = ctx
	}
}

// StorageEvents returns the coalesced enqueue channel for storage watch events.
func (h *Hooks) StorageEvents() chan event.GenericEvent {
	if h == nil {
		return nil
	}
	return h.storageEvents
}

// StopCluster tears down watches when a cluster CR is deleted.
func (h *Hooks) StopCluster(namespace, name string) {
	if h == nil {
		return
	}
	key := sdkdiscovery.ClusterWatchKey(namespace, name)
	if h.etcdWatches != nil {
		h.etcdWatches.Stop(key)
	}
	if h.driftWatches != nil {
		h.driftWatches.Stop(key)
	}
}

// EnsureWatches starts or refreshes etcd/config-storage watches for centralized delivery.
func (h *Hooks) EnsureWatches(cluster client.Object, handle *sdkcluster.Handle) {
	if h == nil || cluster == nil || handle == nil {
		return
	}
	h.ensureEtcdWatch(cluster, handle)
	h.ensureConfigDriftWatch(cluster, handle)
}

// ReconcileDrift compares desired config with centralized storage and reports via patch.
func (h *Hooks) ReconcileDrift(ctx context.Context, handle *sdkcluster.Handle, patch func(drifted bool, msg string)) error {
	if h == nil || handle == nil || !sdkconfig.UsesCentralizedConfigStorage(handle) {
		return nil
	}
	wr := &sdkconfig.Reconciler{Client: h.Client}
	drifted, msg, err := wr.CheckConfigDrift(ctx, handle)
	if err != nil {
		log.FromContext(ctx).Error(err, "config drift check failed")
		return nil
	}
	if patch != nil {
		patch(drifted, msg)
	}
	return nil
}

func (h *Hooks) ensureEtcdWatch(cluster client.Object, handle *sdkcluster.Handle) {
	if h.etcdWatches == nil || h.watchCtx == nil {
		return
	}
	endpoints := resolveEtcdWatchEndpoints(handle)
	if len(endpoints) == 0 {
		return
	}
	key := sdkdiscovery.ClusterWatchKey(cluster.GetNamespace(), cluster.GetName())
	enqueue := func() {
		h.enqueueStorageEvent(cluster, "etcd")
	}
	_ = h.etcdWatches.Ensure(h.watchCtx, key, sdkdiscovery.EtcdWatchConfig{
		Endpoints: endpoints,
		Prefix:    handle.Config.Publish.Prefix,
	}, enqueue)
}

func (h *Hooks) ensureConfigDriftWatch(cluster client.Object, handle *sdkcluster.Handle) {
	if h.driftWatches == nil || h.watchCtx == nil {
		return
	}
	key := sdkdiscovery.ClusterWatchKey(cluster.GetNamespace(), cluster.GetName())
	if !sdkconfig.UsesCentralizedConfigStorage(handle) {
		h.driftWatches.Stop(key)
		return
	}
	wr := &sdkconfig.Reconciler{Client: h.Client}
	d, cleanup, err := wr.ResolveStorageDelivery(h.watchCtx, handle)
	if cleanup != nil {
		cleanup()
	}
	if err != nil || len(d.Endpoints) == 0 {
		return
	}
	enqueue := func() {
		h.enqueueStorageEvent(cluster, "config-drift")
	}
	_ = h.driftWatches.Ensure(h.watchCtx, key, d, enqueue)
}

func (h *Hooks) enqueueStorageEvent(cluster client.Object, watchSource string) {
	if h.storageEvents == nil || cluster == nil {
		return
	}
	evObj, ok := cluster.DeepCopyObject().(client.Object)
	if !ok {
		return
	}
	ev := event.GenericEvent{Object: evObj}
	select {
	case h.storageEvents <- ev:
	default:
		select {
		case <-h.storageEvents:
		default:
		}
		select {
		case h.storageEvents <- ev:
		default:
			if h.watchCtx != nil {
				log.FromContext(h.watchCtx).V(1).Info(
					"storage watch event dropped after coalesce",
					"cluster", cluster.GetNamespace()+"/"+cluster.GetName(),
					"source", watchSource,
				)
			}
		}
	}
}

func resolveEtcdWatchEndpoints(h *sdkcluster.Handle) []string {
	mode := strings.TrimSpace(h.Config.Publish.Mode)
	if mode != sdkconfig.PublishModeEtcd && mode != sdkconfig.PublishModeTarantool {
		return nil
	}
	target := h.Config.Publish
	endpoints := append([]string(nil), target.Endpoints...)
	if len(endpoints) == 0 && mode == sdkconfig.PublishModeEtcd && len(h.Plat.Etcd.Endpoints) > 0 {
		endpoints = append(endpoints, h.Plat.Etcd.Endpoints...)
	}
	if len(endpoints) == 0 && mode == sdkconfig.PublishModeTarantool && len(h.Plat.ConfigStorage.Endpoints) > 0 {
		endpoints = append(endpoints, h.Plat.ConfigStorage.Endpoints...)
	}
	if len(endpoints) == 0 && target.Managed {
		if mode == sdkconfig.PublishModeEtcd {
			endpoints = sdkconfig.EtcdClientEndpoints(h)
		} else {
			endpoints = sdkconfig.ConfigStorageClientEndpoints(h)
		}
	}
	return endpoints
}
