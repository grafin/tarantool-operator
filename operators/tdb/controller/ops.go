package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	tdbops "tarantool-operator/operators/tdb/internal/ops"
)

// OpsReconciler is the shared backup/restore controller base.
type OpsReconciler = tdbops.Reconciler

// NewOpsReconciler builds shared ops controller dependencies.
func NewOpsReconciler(mgr ctrl.Manager, jobsImage string) OpsReconciler {
	return tdbops.NewReconciler(mgr, jobsImage)
}
