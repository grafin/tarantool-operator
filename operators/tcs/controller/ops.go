package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	tcsops "tarantool-operator/operators/tcs/internal/ops"
)

type OpsReconciler = tcsops.Reconciler

func NewOpsReconciler(mgr ctrl.Manager, jobsImage string) OpsReconciler {
	return tcsops.NewReconciler(mgr, jobsImage)
}
