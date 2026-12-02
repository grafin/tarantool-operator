package controller

import (
	"context"
	"fmt"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsops "tarantool-operator/operators/tcs/internal/ops"
	"tarantool-operator/pkg/sdk/backup"
)

type TcsRestoreReconciler struct {
	OpsReconciler
}

// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsrestores,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsrestores/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch

func (r *TcsRestoreReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("tcsrestore", req.NamespacedName)

	var restoreCR tcsv1.TcsRestore
	if err := r.Get(ctx, req.NamespacedName, &restoreCR); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	clusterName := strings.TrimSpace(restoreCR.Spec.ClusterName)
	if clusterName == "" {
		return ctrl.Result{}, nil
	}

	h, err := r.LoadHandle(ctx, clusterName, restoreCR.Namespace)
	if err != nil {
		logger.Error(err, "load cluster handle")
		return ctrl.Result{RequeueAfter: tcsops.RequeueAfter}, nil
	}

	h.Ops.Restore = tcsops.RestoreSpecFromCR(&restoreCR)
	image := r.JobsImage(h)
	jobPrefix := fmt.Sprintf("%s-restore-%d", restoreCR.Name, restoreCR.Generation)
	opts := backup.RestoreOptions{
		Owner:              &restoreCR,
		StatusOnly:         true,
		AppliedFingerprint: restoreCR.Status.Fingerprint,
		CredsAppliedFP:     restoreCR.Status.CredsFingerprint,
		JobPrefix:          jobPrefix,
	}

	ready, waitMsg, readyErr := backup.RestoreScaffoldReady(ctx, r.Client, h)
	if readyErr != nil {
		return ctrl.Result{}, readyErr
	}
	if !ready {
		_ = tcsops.PatchRestoreStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsRestoreStatus) {
			st.Phase = backup.PhasePending
			st.JobName = jobPrefix
		})
		logger.Info("restore scaffold pending", "message", waitMsg)
		return tcsops.RequeueOnProgress(ctrl.Result{}), nil
	}

	rr, restoreErr := (&backup.RestoreManager{Client: r.Client, Scheme: r.Scheme}).ReconcileOpts(ctx, h, image, opts)
	if restoreErr != nil {
		_ = tcsops.PatchRestoreStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsRestoreStatus) {
			st.Phase = backup.PhaseFailed
			st.JobName = rr.JobName
			st.Fingerprint = rr.Fingerprint
		})
		return ctrl.Result{}, restoreErr
	}

	if !rr.Done {
		_ = tcsops.PatchRestoreStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsRestoreStatus) {
			st.Phase = rr.Phase
			st.JobName = rr.JobName
			if rr.Fingerprint != "" {
				st.Fingerprint = rr.Fingerprint
			}
		})
		return tcsops.RequeueOnProgress(ctrl.Result{}), nil
	}

	fp := rr.Fingerprint
	opts.AppliedFingerprint = fp
	credsBusy, credsErr := backup.ReconcileRestoreCredsOpts(ctx, r.Client, r.Scheme, h, image, opts)
	if credsErr != nil {
		return ctrl.Result{}, credsErr
	}
	if credsBusy {
		_ = tcsops.PatchRestoreStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsRestoreStatus) {
			st.Phase = backup.PhaseRunning
			st.JobName = rr.JobName
			st.Fingerprint = fp
		})
		return tcsops.RequeueOnProgress(ctrl.Result{}), nil
	}

	_ = tcsops.PatchRestoreStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsRestoreStatus) {
		st.Phase = backup.PhaseSucceeded
		st.JobName = rr.JobName
		st.Fingerprint = fp
		st.CredsFingerprint = fp
	})
	return ctrl.Result{}, nil
}

func (r *TcsRestoreReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tcsv1.TcsRestore{}).
		Owns(&batchv1.Job{}).
		Owns(&corev1.ConfigMap{}).
		Complete(r)
}
