// Package pipeline orchestrates platform reconcile steps for any product CR.
// Products build cluster.Handle (adapt) and call Reconcile.
package pipeline

import (
	"context"

	ctrl "sigs.k8s.io/controller-runtime"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/runtime/observe"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// Capabilities is the dependency bundle injected into the pipeline.
type Capabilities struct {
	Observer observe.TopologyObserver
}

// Reconciler runs the shared platform pipeline.
type Reconciler struct {
	Options sdktypes.PipelineOptions
	// Caps optional wiring. Zero value keeps legacy paths.
	Caps Capabilities
}

// Reconcile executes the platform control loop for a prepared Handle.
//
// Order (TDB cntdb parity):
//  1. restore early (scaffold → member Jobs; blocks while Jobs run)
//  2. workloads ReconcileAll + recovery gates
//  3. config publish → restore-creds → bootstrap
//  4. post: config restart → upgrade → rebalance → discover → backup
//  5. product addons (gRPC, scheduler, …)
func (r *Reconciler) Reconcile(ctx context.Context, h *cluster.Handle) (ctrl.Result, error) {
	opt, err := r.prepareOptions(h)
	if err != nil {
		return ctrl.Result{}, err
	}
	img := jobsImage(opt, h)

	if res, done, err := reconcileRestoreEarlyPhase(ctx, opt, h, img); done {
		return res, err
	}
	wr, res, done, err := reconcileWorkloadsPhase(ctx, opt, h)
	if done {
		return res, err
	}
	if res, done, err := reconcileConfigPostPhase(ctx, opt, h, img, wr); done {
		return res, err
	}
	if res, done, err := reconcileAddonsPhase(ctx, opt, h); done {
		return res, err
	}
	return ctrl.Result{}, nil
}
