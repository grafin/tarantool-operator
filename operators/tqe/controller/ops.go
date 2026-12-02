package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	tqeops "tarantool-operator/operators/tqe/internal/ops"
)

type OpsReconciler = tqeops.Reconciler

func NewOpsReconciler(mgr ctrl.Manager, jobsImage string) OpsReconciler {
	return tqeops.NewReconciler(mgr, jobsImage)
}
