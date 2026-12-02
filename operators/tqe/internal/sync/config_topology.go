package sync

import (
	"context"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
)

// ProductGroupsFromConfig patches TqeStorage/TqeRouters replica counts from spec.config.groups.
func ProductGroupsFromConfig(ctx context.Context, c client.Client, tqe *tqev1.TqeCluster) error {
	return sdkconfig.SyncProductGroupsFromConfig(tqe.Spec.Config,
		func(replicasets, replicas int32) error {
			key := types.NamespacedName{Namespace: tqe.Namespace, Name: "storages"}
			return sdkconfig.PatchStorageGroupTopology(ctx, c, key, tqe.Name, replicasets, replicas, &tqev1.TqeStorage{}, func(s *tqev1.TqeStorage) (string, int32, int32, func(int32, int32)) {
				return s.Spec.ClusterName, s.Spec.Replicasets, s.Spec.Replicas, func(rs, r int32) {
					s.Spec.Replicasets, s.Spec.Replicas = rs, r
				}
			})
		},
		func(replicas int32) error {
			key := types.NamespacedName{Namespace: tqe.Namespace, Name: "routers"}
			return sdkconfig.PatchRouterGroupTopology(ctx, c, key, tqe.Name, replicas, &tqev1.TqeRouters{}, func(ro *tqev1.TqeRouters) (string, int32, func(int32)) {
				return ro.Spec.ClusterName, ro.Spec.Replicas, func(r int32) { ro.Spec.Replicas = r }
			})
		},
	)
}
