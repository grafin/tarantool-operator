package wiring

import (
	"context"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tqeadapt "tarantool-operator/operators/tqe/adapt"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/workload"
)

// TtReplicaset returns platform wiring for TQE TtReplicaset workloads.
func TtReplicaset() ttcontroller.ReplicasetWiring {
	return ttcontroller.BuildStorageRouterReplicaset(ttcontroller.StorageRouterReplicasetHooks[
		tqev1.TqeCluster,
		tqev1.TqeStorage,
		tqev1.TqeRouters,
	]{
		OptionalProduct: optionalProduct,
		LoadProduct: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tqev1.TqeCluster) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.ClusterName}, dst)
		},
		LoadStorage: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tqev1.TqeStorage) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.Group}, dst)
		},
		LoadRouters: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tqev1.TqeRouters) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.Group}, dst)
		},
		StoragePersist: groupPersistence,
		Aggregate: func(clusterCR *ttv2alpha1.TtCluster, product *tqev1.TqeCluster, storages []*tqev1.TqeStorage, routers []*tqev1.TqeRouters, rs *ttv2alpha1.TtReplicaset) *cluster.Handle {
			return tqeadapt.AggregateMultiCR(tqeadapt.MultiCRInput{
				Cluster:     clusterCR,
				Product:     product,
				Storages:    storages,
				Routers:     routers,
				Replicasets: []ttv2alpha1.TtReplicaset{*rs},
			})
		},
	})
}

func optionalProduct(p *tqev1.TqeCluster) *tqev1.TqeCluster {
	if p == nil || p.Name == "" {
		return nil
	}
	return p
}

func groupPersistence(s *tqev1.TqeStorage) workload.ReplicasetPersistence {
	if s == nil {
		return workload.ReplicasetPersistence{}
	}
	return ttcontroller.GroupPersistenceFromCommon(s.Spec.Persistence, s.Spec.PodTemplate)
}
