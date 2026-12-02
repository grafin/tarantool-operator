package addons

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// MultiCR reconciles TCS product addons (scheduler Deployment) for TtCluster pipeline.
type MultiCR struct {
	Client  client.Client
	Scheme  *runtime.Scheme
	Product *tcsv1.TcsCluster
}

var _ sdktypes.AddonReconciler = (*MultiCR)(nil)

func (a *MultiCR) ReconcileAddons(ctx context.Context, _ sdktypes.ClusterObject, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	if a == nil || a.Client == nil || a.Product == nil {
		return ctrl.Result{}, nil
	}
	return (&Scheduler{Client: a.Client, Scheme: a.Scheme}).reconcileProduct(ctx, a.Product, plat)
}
