package controller

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/workload"
)

func OptionalGet(ctx context.Context, c client.Client, ns, name string, obj client.Object) error {
	return sdkadapt.OptionalGet(ctx, c, ns, name, obj)
}

// ListClusterReplicasets returns TtReplicasets owned by cluster name.
func ListClusterReplicasets(ctx context.Context, c client.Client, cluster *ttv2alpha1.TtCluster) ([]ttv2alpha1.TtReplicaset, error) {
	var rsList ttv2alpha1.TtReplicasetList
	if err := c.List(ctx, &rsList, client.InNamespace(cluster.Namespace), client.MatchingFields{
		ttClusterIndexName: cluster.Name,
	}); err != nil {
		return nil, err
	}
	return rsList.Items, nil
}

func ApplyReplicasetPodTemplate(rs *ttv2alpha1.TtReplicaset, persist workload.ReplicasetPersistence) workload.ReplicasetPersistence {
	return applyReplicasetPodTemplate(rs, persist)
}

func GroupPersistenceFromCommon(p *commonv1.GroupPersistenceSpec, pt *commonv1.PodTemplateSpec) workload.ReplicasetPersistence {
	return groupPersistenceFromCommon(p, pt)
}

func applyReplicasetPodTemplate(rs *ttv2alpha1.TtReplicaset, persist workload.ReplicasetPersistence) workload.ReplicasetPersistence {
	if rs != nil && rs.Spec.PodTemplate != nil {
		return workload.PersistenceFromPodTemplate(rs.Spec.PodTemplate, persist)
	}
	return persist
}

func groupPersistenceFromCommon(p *commonv1.GroupPersistenceSpec, pt *commonv1.PodTemplateSpec) workload.ReplicasetPersistence {
	empty := workload.ReplicasetPersistence{}
	if p == nil {
		if pt != nil {
			return workload.PersistenceFromPodTemplate(pt, empty)
		}
		return empty
	}
	if p.Data != nil {
		empty.DataSize = p.Data.Size
		empty.DataStorageClass = p.Data.StorageClassName
	}
	if p.Wal != nil {
		empty.WalEnabled = true
		empty.WalSize = p.Wal.Size
		empty.WalStorageClass = p.Wal.StorageClassName
		if empty.WalStorageClass == "" {
			empty.WalStorageClass = empty.DataStorageClass
		}
	}
	if pt != nil {
		empty = workload.PersistenceFromPodTemplate(pt, empty)
	}
	return empty
}
