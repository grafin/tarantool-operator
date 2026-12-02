package sync

import (
	"context"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
)

// ProductGroupsFromConfig patches TdbStorage/TdbRouters replica counts from spec.config.groups.
func ProductGroupsFromConfig(ctx context.Context, c client.Client, tdb *tdbv1alpha1.TdbCluster) error {
	return sdkconfig.SyncProductGroupsFromConfig(tdb.Spec.Config,
		func(replicasets, replicas int32) error {
			key := types.NamespacedName{Namespace: tdb.Namespace, Name: "storages"}
			return sdkconfig.PatchStorageGroupTopology(ctx, c, key, tdb.Name, replicasets, replicas, &tdbv1alpha1.TdbStorage{}, func(s *tdbv1alpha1.TdbStorage) (string, int32, int32, func(int32, int32)) {
				return s.Spec.ClusterName, s.Spec.Replicasets, s.Spec.Replicas, func(rs, r int32) {
					s.Spec.Replicasets, s.Spec.Replicas = rs, r
				}
			})
		},
		func(replicas int32) error {
			key := types.NamespacedName{Namespace: tdb.Namespace, Name: "routers"}
			return sdkconfig.PatchRouterGroupTopology(ctx, c, key, tdb.Name, replicas, &tdbv1alpha1.TdbRouters{}, func(ro *tdbv1alpha1.TdbRouters) (string, int32, func(int32)) {
				return ro.Spec.ClusterName, ro.Spec.Replicas, func(r int32) { ro.Spec.Replicas = r }
			})
		},
	)
}
