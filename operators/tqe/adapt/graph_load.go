package adapt

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	"tarantool-operator/pkg/sdk/cluster"
)

// LoadTQEGraph loads the multi-CR graph for a cluster name (TtCluster + product + groups).
func LoadTQEGraph(ctx context.Context, c client.Client, ns, clusterName string) (MultiCRInput, error) {
	out := MultiCRInput{}

	var tt ttv2alpha1.TtCluster
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: clusterName}, &tt); err != nil {
		return out, err
	}
	out.Cluster = &tt

	var product tqev1.TqeCluster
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

	storages, err := sdkadapt.ListByClusterName(ctx, c, ns, clusterName, &tqev1.TqeStorageList{},
		func(l *tqev1.TqeStorageList) []tqev1.TqeStorage { return l.Items },
		func(s *tqev1.TqeStorage) string { return s.Spec.ClusterName },
	)
	if err != nil {
		return out, err
	}
	out.Storages = storages

	routers, err := sdkadapt.ListByClusterName(ctx, c, ns, clusterName, &tqev1.TqeRoutersList{},
		func(l *tqev1.TqeRoutersList) []tqev1.TqeRouters { return l.Items },
		func(ro *tqev1.TqeRouters) string { return ro.Spec.ClusterName },
	)
	if err != nil {
		return out, err
	}
	out.Routers = routers
	return out, nil
}

// OpsHandle builds a pipeline handle for ops Jobs against a TQE cluster graph.
func OpsHandle(ctx context.Context, c client.Client, ns, clusterName string) (*MultiCRInput, *cluster.Handle, error) {
	graph, err := LoadTQEGraph(ctx, c, ns, clusterName)
	if err != nil {
		return nil, nil, err
	}
	if graph.Cluster == nil {
		return &graph, nil, nil
	}
	return &graph, AggregateMultiCR(graph), nil
}
