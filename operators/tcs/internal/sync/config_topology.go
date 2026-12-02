package sync

import (
	"context"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
)

// ProductGroupsFromConfig patches TcsAggregator replica counts from spec.config.groups.
func ProductGroupsFromConfig(ctx context.Context, c client.Client, tcs *tcsv1.TcsCluster) error {
	return sdkconfig.SyncProductGroupsFromConfig(tcs.Spec.Config,
		func(replicasets, replicas int32) error {
			key := types.NamespacedName{Namespace: tcs.Namespace, Name: "aggregators"}
			return sdkconfig.PatchStorageGroupTopology(ctx, c, key, tcs.Name, replicasets, replicas, &tcsv1.TcsAggregator{}, func(a *tcsv1.TcsAggregator) (string, int32, int32, func(int32, int32)) {
				return a.Spec.ClusterName, a.Spec.Replicasets, a.Spec.Replicas, func(rs, r int32) {
					a.Spec.Replicasets, a.Spec.Replicas = rs, r
				}
			})
		},
		nil,
	)
}
