package adapt

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	"tarantool-operator/pkg/sdk/cluster"
)

// LoadTDBGraph loads the multi-CR graph for a cluster name (TtCluster + product + groups).
func LoadTDBGraph(ctx context.Context, c client.Client, ns, clusterName string) (MultiCRInput, error) {
	out := MultiCRInput{}

	var tt ttv2alpha1.TtCluster
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: clusterName}, &tt); err != nil {
		return out, err
	}
	out.Cluster = &tt

	var product tdbv1alpha1.TdbCluster
	if err := sdkadapt.OptionalGet(ctx, c, ns, clusterName, &product); err != nil {
		return out, err
	}
	if product.Name != "" {
		out.Product = &product
	}

	var rsList ttv2alpha1.TtReplicasetList
	if err := c.List(ctx, &rsList, client.InNamespace(ns), client.MatchingFields{
		sdkadapt.TtClusterIndexField: clusterName,
	}); err != nil {
		return out, err
	}
	out.Replicasets = rsList.Items

	storages, err := sdkadapt.ListByClusterName(ctx, c, ns, clusterName, &tdbv1alpha1.TdbStorageList{},
		func(l *tdbv1alpha1.TdbStorageList) []tdbv1alpha1.TdbStorage { return l.Items },
		func(s *tdbv1alpha1.TdbStorage) string { return s.Spec.ClusterName },
	)
	if err != nil {
		return out, err
	}
	out.Storages = storages

	routers, err := sdkadapt.ListByClusterName(ctx, c, ns, clusterName, &tdbv1alpha1.TdbRoutersList{},
		func(l *tdbv1alpha1.TdbRoutersList) []tdbv1alpha1.TdbRouters { return l.Items },
		func(ro *tdbv1alpha1.TdbRouters) string { return ro.Spec.ClusterName },
	)
	if err != nil {
		return out, err
	}
	out.Routers = routers
	return out, nil
}

// OpsHandle builds a pipeline handle for backup/restore Jobs against a cluster graph.
func OpsHandle(ctx context.Context, c client.Client, ns, clusterName string) (*MultiCRInput, *cluster.Handle, error) {
	graph, err := LoadTDBGraph(ctx, c, ns, clusterName)
	if err != nil {
		return nil, nil, err
	}
	if graph.Cluster == nil {
		return &graph, nil, nil
	}
	return &graph, AggregateMultiCR(graph), nil
}
