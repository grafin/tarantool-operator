package config

import (
	"strings"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// EtcdRuntimeFromConfigStorage maps product etcd config storage to runtime spec + replica count.
func EtcdRuntimeFromConfigStorage(cs commonv1.ConfigStorageSpec, clusterName string) (sdktypes.EtcdRuntime, int) {
	if cs.Etcd == nil {
		return sdktypes.EtcdRuntime{}, 0
	}
	etcd := cs.Etcd
	if ext := etcd.External; ext != nil {
		out := sdktypes.EtcdRuntime{
			Prefix:    strings.TrimSpace(ext.Prefix),
			Endpoints: append([]string(nil), ext.Endpoints...),
		}
		if out.Prefix == "" && clusterName != "" {
			out.Prefix = "/" + clusterName
		}
		return out, 0
	}
	if managed := etcd.Managed; managed != nil {
		n := int(managed.Replicas)
		if n <= 0 {
			n = 3
		}
		out := sdktypes.EtcdRuntime{Prefix: etcdPrefixForCluster(clusterName)}
		if p := managed.Persistence; p != nil {
			out.PersistenceSize = strings.TrimSpace(p.Size)
			out.PersistenceSC = strings.TrimSpace(p.StorageClass)
		}
		return out, n
	}
	return sdktypes.EtcdRuntime{}, 0
}

// ConfigStorageRuntimeFromSpec maps product tarantool config storage to runtime spec + replica count.
func ConfigStorageRuntimeFromSpec(cs commonv1.ConfigStorageSpec, clusterName string) (sdktypes.ConfigStorageRuntime, int) {
	if cs.Tarantool == nil {
		return sdktypes.ConfigStorageRuntime{}, 0
	}
	tcs := cs.Tarantool
	if ext := tcs.External; ext != nil {
		out := sdktypes.ConfigStorageRuntime{
			Prefix:    strings.TrimSpace(ext.Prefix),
			Endpoints: append([]string(nil), ext.Endpoints...),
		}
		if out.Prefix == "" && clusterName != "" {
			out.Prefix = "/" + clusterName
		}
		return out, 0
	}
	if managed := tcs.Managed; managed != nil {
		n := int(managed.Replicas)
		if n <= 0 {
			n = 3
		}
		out := sdktypes.ConfigStorageRuntime{Prefix: storagePrefixForCluster(clusterName, managed)}
		if p := managed.Persistence; p != nil {
			out.PersistenceSize = strings.TrimSpace(p.Size)
			out.PersistenceSC = strings.TrimSpace(p.StorageClass)
		}
		return out, n
	}
	return sdktypes.ConfigStorageRuntime{}, 0
}

func etcdPrefixForCluster(clusterName string) string {
	if strings.TrimSpace(clusterName) != "" {
		return "/" + clusterName
	}
	return DefaultEtcdPrefix
}

func storagePrefixForCluster(clusterName string, managed *commonv1.ManagedTarantoolStorageSpec) string {
	if managed != nil && strings.TrimSpace(managed.Prefix) != "" {
		return strings.TrimSpace(managed.Prefix)
	}
	if strings.TrimSpace(clusterName) != "" {
		return "/" + clusterName
	}
	return DefaultEtcdPrefix
}
