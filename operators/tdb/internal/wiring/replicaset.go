package wiring

import (
	"context"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tdbadapt "tarantool-operator/operators/tdb/adapt"
	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/workload"
)

// TtReplicaset returns platform wiring for TDB TtReplicaset workloads.
func TtReplicaset() ttcontroller.ReplicasetWiring {
	return ttcontroller.BuildStorageRouterReplicaset(ttcontroller.StorageRouterReplicasetHooks[
		tdbv1alpha1.TdbCluster,
		tdbv1alpha1.TdbStorage,
		tdbv1alpha1.TdbRouters,
	]{
		OptionalProduct: optionalProduct,
		LoadProduct: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tdbv1alpha1.TdbCluster) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.ClusterName}, dst)
		},
		LoadStorage: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tdbv1alpha1.TdbStorage) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.Group}, dst)
		},
		LoadRouters: func(ctx context.Context, c client.Client, rs *ttv2alpha1.TtReplicaset, dst *tdbv1alpha1.TdbRouters) error {
			return c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.Group}, dst)
		},
		StoragePersist: groupPersistence,
		Aggregate: func(clusterCR *ttv2alpha1.TtCluster, product *tdbv1alpha1.TdbCluster, storages []*tdbv1alpha1.TdbStorage, routers []*tdbv1alpha1.TdbRouters, rs *ttv2alpha1.TtReplicaset) *cluster.Handle {
			return tdbadapt.AggregateMultiCR(tdbadapt.MultiCRInput{
				Cluster:     clusterCR,
				Product:     product,
				Storages:    storages,
				Routers:     routers,
				Replicasets: []ttv2alpha1.TtReplicaset{*rs},
			})
		},
	})
}

func optionalProduct(p *tdbv1alpha1.TdbCluster) *tdbv1alpha1.TdbCluster {
	if p == nil || p.Name == "" {
		return nil
	}
	return p
}

func groupPersistence(s *tdbv1alpha1.TdbStorage) workload.ReplicasetPersistence {
	if s == nil {
		return workload.ReplicasetPersistence{}
	}
	return ttcontroller.GroupPersistenceFromCommon(s.Spec.Persistence, s.Spec.PodTemplate)
}
