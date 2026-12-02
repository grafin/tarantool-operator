package adapt

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	"tarantool-operator/pkg/sdk/cluster"
)

// LoadTCSGraph loads the multi-CR graph for a cluster name (TtCluster + product + groups).
func LoadTCSGraph(ctx context.Context, c client.Client, ns, clusterName string) (MultiCRInput, error) {
	out := MultiCRInput{}

	var tt ttv2alpha1.TtCluster
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: clusterName}, &tt); err != nil {
		return out, err
	}
	out.Cluster = &tt

	var product tcsv1.TcsCluster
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

	aggregators, err := sdkadapt.ListByClusterName(ctx, c, ns, clusterName, &tcsv1.TcsAggregatorList{},
		func(l *tcsv1.TcsAggregatorList) []tcsv1.TcsAggregator { return l.Items },
		func(a *tcsv1.TcsAggregator) string { return a.Spec.ClusterName },
	)
	if err != nil {
		return out, err
	}
	out.Aggregators = aggregators
	return out, nil
}

// OpsHandle builds a pipeline handle for ops Jobs against a TCS cluster graph.
func OpsHandle(ctx context.Context, c client.Client, ns, clusterName string) (*MultiCRInput, *cluster.Handle, error) {
	graph, err := LoadTCSGraph(ctx, c, ns, clusterName)
	if err != nil {
		return nil, nil, err
	}
	if graph.Cluster == nil {
		return &graph, nil, nil
	}
	return &graph, AggregateMultiCR(graph), nil
}
