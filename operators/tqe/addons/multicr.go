package addons

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// MultiCR reconciles TQE product addons (gRPC STS) for TtCluster pipeline.
type MultiCR struct {
	Client  client.Client
	Scheme  *runtime.Scheme
	Product *tqev1.TqeCluster
}

var _ sdktypes.AddonReconciler = (*MultiCR)(nil)

func (a *MultiCR) ReconcileAddons(ctx context.Context, _ sdktypes.ClusterObject, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	if a == nil || a.Client == nil || a.Product == nil {
		return ctrl.Result{}, nil
	}
	return (&GRPC{Client: a.Client, Scheme: a.Scheme}).reconcileProduct(ctx, a.Product, plat)
}
