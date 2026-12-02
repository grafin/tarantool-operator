package workload

import (
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/topology"
)

func resolveImage(h *cluster.Handle) string {
	if h == nil || h.Plat.Images.App == "" {
		return DefaultImage
	}
	return h.Plat.Images.App
}

func resolveEtcdImage(h *cluster.Handle) string {
	if h == nil || h.Plat.Images.Etcd == "" {
		return DefaultEtcdImage
	}
	return h.Plat.Images.Etcd
}

func storageVolumeSize(h *cluster.Handle) string {
	if h != nil && h.Plat.Persistence.Size != "" {
		return h.Plat.Persistence.Size
	}
	return DefaultDataSize
}

func storageStorageClass(h *cluster.Handle) string {
	if h == nil {
		return ""
	}
	return h.Plat.Persistence.StorageClassName
}

func walStorageClass(h *cluster.Handle) string {
	if h == nil {
		return ""
	}
	if h.Plat.Persistence.WALStorageClass != "" {
		return h.Plat.Persistence.WALStorageClass
	}
	return storageStorageClass(h)
}

func etcdVolumeSize(h *cluster.Handle) string {
	if h != nil && h.Plat.Etcd.PersistenceSize != "" {
		return h.Plat.Etcd.PersistenceSize
	}
	return DefaultEtcdSize
}

func etcdStorageClass(h *cluster.Handle) string {
	if h == nil {
		return ""
	}
	return h.Plat.Etcd.PersistenceSC
}

// WalEnabled reports whether a separate WAL PVC is configured for storage pods.
func WalEnabled(h *cluster.Handle) bool {
	return h != nil && h.Plat.Persistence.WALEnabled
}

func walEnabled(h *cluster.Handle) bool { return WalEnabled(h) }

func walVolumeSize(h *cluster.Handle) string {
	if h != nil && h.Plat.Persistence.WALSize != "" {
		return h.Plat.Persistence.WALSize
	}
	return storageVolumeSize(h)
}

func etcdCount(h *cluster.Handle) int {
	return topology.EtcdCount(h.Plat.Topology)
}

func routerDesired(h *cluster.Handle) (int, int, bool) {
	return topology.RouterDesired(h.Plat.Topology)
}

func storageDesired(h *cluster.Handle) (int, int) {
	return topology.StorageShardsRF(h.Plat.Topology)
}

func tcmEnabled(h *cluster.Handle) bool {
	if h == nil {
		return true
	}
	return h.Plat.TCM.Enabled
}

func tcmReplicaCount(h *cluster.Handle) int {
	if !tcmEnabled(h) {
		return 0
	}
	if h.Plat.TCM.ReplicaCount > 0 {
		return h.Plat.TCM.ReplicaCount
	}
	return 1
}

func ResolveImage(h *cluster.Handle) string {
	return resolveImage(h)
}
