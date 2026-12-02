package wiring

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tqeadapt "tarantool-operator/operators/tqe/adapt"
	tqeaddons "tarantool-operator/operators/tqe/addons"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// TtCluster returns platform wiring for TQE multi-CR.
func TtCluster() ttcontroller.ClusterWiring {
	return ttcontroller.NewClusterWiring(
		ttcontroller.ClusterHandleFromGraph(tqeadapt.LoadTQEGraph, func(g tqeadapt.MultiCRInput) bool {
			return g.Product != nil
		}, tqeadapt.AggregateMultiCR),
		ttcontroller.ClusterAddonsFromGraph(tqeadapt.LoadTQEGraph, func(g tqeadapt.MultiCRInput) bool {
			return g.Product != nil
		}, func(
			_ context.Context,
			c client.Client,
			scheme *runtime.Scheme,
			_ *ttv2alpha1.TtCluster,
			_ *sdkcluster.Handle,
			_ string,
			graph tqeadapt.MultiCRInput,
		) (sdktypes.AddonReconciler, error) {
			return &tqeaddons.MultiCR{
				Client:  c,
				Scheme:  scheme,
				Product: graph.Product,
			}, nil
		}),
		ttcontroller.WatchGroup(&tqev1.TqeStorage{}, groupClusterName),
		ttcontroller.WatchGroup(&tqev1.TqeRouters{}, groupClusterName),
	)
}

func groupClusterName(obj client.Object) string {
	switch o := obj.(type) {
	case *tqev1.TqeStorage:
		return o.Spec.ClusterName
	case *tqev1.TqeRouters:
		return o.Spec.ClusterName
	default:
		return ""
	}
}
