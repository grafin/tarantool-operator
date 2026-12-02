// Package topology computes desired pod counts from resolved SDK topology numbers.
// It must not import product API kinds; CR → TopologySpec mapping lives in product/adapt or cntdb/meta.
package topology

import (
	"math"

	sdktypes "tarantool-operator/pkg/sdk/types"
)

// StorageShardsRF returns storage replicasetCount and replicaCount from a resolved TopologySpec.
func StorageShardsRF(t sdktypes.TopologySpec) (int, int) {
	return t.StorageShards, t.StorageReplicas
}

// RouterDesired returns router shards, RF, and enabled from a resolved TopologySpec.
func RouterDesired(t sdktypes.TopologySpec) (int, int, bool) {
	return t.RouterShards, t.RouterReplicas, t.RouterEnabled
}

// EtcdCount returns etcd replica count from a resolved TopologySpec.
func EtcdCount(t sdktypes.TopologySpec) int {
	return t.EtcdCount
}

// DesiredStoragePods returns shards * RF.
func DesiredStoragePods(t sdktypes.TopologySpec) int {
	return t.StorageShards * t.StorageReplicas
}

// DesiredRouterPods returns router shards * RF when router is enabled.
func DesiredRouterPods(t sdktypes.TopologySpec) int {
	if !t.RouterEnabled {
		return 0
	}
	return t.RouterShards * t.RouterReplicas
}

// DesiredEtcdPods returns etcd replica count.
func DesiredEtcdPods(t sdktypes.TopologySpec) int {
	return t.EtcdCount
}

// ConfigStorageCount returns config.storage replica count.
func ConfigStorageCount(t sdktypes.TopologySpec) int {
	return t.ConfigStorageCount
}

// DesiredConfigStoragePods returns managed config.storage replica count.
func DesiredConfigStoragePods(t sdktypes.TopologySpec) int {
	return t.ConfigStorageCount
}

// DesiredTCMPods returns TCM replicas when TCM is enabled.
func DesiredTCMPods(plat sdktypes.PlatformSpec) int {
	if !plat.TCM.Enabled {
		return 0
	}
	if plat.TCM.ReplicaCount > 0 {
		return plat.TCM.ReplicaCount
	}
	return 1
}

// DesiredClusterPods is storage+router+etcd+tcm for Ready gating.
func DesiredClusterPods(plat sdktypes.PlatformSpec) int {
	return DesiredStoragePods(plat.Topology) +
		DesiredRouterPods(plat.Topology) +
		DesiredEtcdPods(plat.Topology) +
		DesiredConfigStoragePods(plat.Topology) +
		DesiredTCMPods(plat)
}

// Int32Count converts a non-negative pod/replica count to int32 for status fields.
// Spec counts are small; values outside [0, MaxInt32] clamp (satisfies gosec G115).
func Int32Count(n int) int32 {
	if n <= 0 {
		return 0
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}
