package wiring

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tdbadapt "tarantool-operator/operators/tdb/adapt"
	tdaddons "tarantool-operator/operators/tdb/addons"
	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// TtCluster returns platform wiring for TDB multi-CR.
func TtCluster() ttcontroller.ClusterWiring {
	return ttcontroller.NewClusterWiring(
		ttcontroller.ClusterHandleFromGraph(tdbadapt.LoadTDBGraph, func(g tdbadapt.MultiCRInput) bool {
			return g.Product != nil
		}, tdbadapt.AggregateMultiCR),
		ttcontroller.ClusterAddonsFromGraph(tdbadapt.LoadTDBGraph, func(g tdbadapt.MultiCRInput) bool {
			return g.Product != nil
		}, func(
			_ context.Context,
			c client.Client,
			scheme *runtime.Scheme,
			_ *ttv2alpha1.TtCluster,
			h *sdkcluster.Handle,
			jobsImage string,
			graph tdbadapt.MultiCRInput,
		) (sdktypes.AddonReconciler, error) {
			return &tdaddons.MultiCR{
				Client:    c,
				Scheme:    scheme,
				JobsImage: jobsImage,
				Handle:    h,
				Product:   graph.Product,
			}, nil
		}),
		ttcontroller.WatchGroup(&tdbv1alpha1.TdbStorage{}, groupClusterName),
		ttcontroller.WatchGroup(&tdbv1alpha1.TdbRouters{}, groupClusterName),
	)
}

func groupClusterName(obj client.Object) string {
	switch o := obj.(type) {
	case *tdbv1alpha1.TdbStorage:
		return o.Spec.ClusterName
	case *tdbv1alpha1.TdbRouters:
		return o.Spec.ClusterName
	default:
		return ""
	}
}
