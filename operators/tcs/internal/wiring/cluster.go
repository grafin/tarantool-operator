package wiring

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tcsadapt "tarantool-operator/operators/tcs/adapt"
	tcsaddons "tarantool-operator/operators/tcs/addons"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// TtCluster returns platform wiring for TCS multi-CR.
func TtCluster() ttcontroller.ClusterWiring {
	return ttcontroller.NewClusterWiring(
		ttcontroller.ClusterHandleFromGraph(tcsadapt.LoadTCSGraph, func(g tcsadapt.MultiCRInput) bool {
			return g.Product != nil
		}, tcsadapt.AggregateMultiCR),
		ttcontroller.ClusterAddonsFromGraph(tcsadapt.LoadTCSGraph, func(g tcsadapt.MultiCRInput) bool {
			return g.Product != nil
		}, func(
			_ context.Context,
			c client.Client,
			scheme *runtime.Scheme,
			_ *ttv2alpha1.TtCluster,
			_ *sdkcluster.Handle,
			_ string,
			graph tcsadapt.MultiCRInput,
		) (sdktypes.AddonReconciler, error) {
			return &tcsaddons.MultiCR{
				Client:  c,
				Scheme:  scheme,
				Product: graph.Product,
			}, nil
		}),
		ttcontroller.WatchGroup(&tcsv1.TcsAggregator{}, func(obj client.Object) string {
			agg, ok := obj.(*tcsv1.TcsAggregator)
			if !ok {
				return ""
			}
			return agg.Spec.ClusterName
		}),
	)
}
