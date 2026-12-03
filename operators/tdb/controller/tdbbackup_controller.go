package controller

import (
	"context"
	"fmt"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	tdbops "tarantool-operator/operators/tdb/internal/ops"
	"tarantool-operator/pkg/sdk/backup"
	"tarantool-operator/pkg/sdk/platform"
)

// TdbBackupReconciler runs a one-shot box backup Job.
type TdbBackupReconciler struct {
	OpsReconciler
}

// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbbackups,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbbackups/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete

func (r *TdbBackupReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("tdbbackup", req.NamespacedName)

	var cr tdbv1alpha1.TdbBackup
	if err := r.Get(ctx, req.NamespacedName, &cr); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	clusterName := strings.TrimSpace(cr.Spec.ClusterName)
	if clusterName == "" {
		return ctrl.Result{}, nil
	}

	h, err := r.LoadHandle(ctx, clusterName, cr.Namespace)
	if err != nil {
		logger.Error(err, "load cluster handle")
		return ctrl.Result{RequeueAfter: tdbops.RequeueAfter}, nil
	}

	if tdbops.Paused(h, &cr) {
		logger.Info("backup paused by annotation", "annotation", platform.AnnReconciliationLoop)
		err := tdbops.PatchBackupStatus(ctx, r.Client, req.NamespacedName, func(st *tdbv1alpha1.TdbBackupStatus) {
			st.Phase = tdbv1alpha1.PhaseReconcilePaused
		})
		return ctrl.Result{RequeueAfter: tdbops.RequeueAfter}, err
	}

	h.Ops.Backup = tdbops.BackupSpecFromOneShot(&cr)
	image := r.JobsImage(h)
	jobName := fmt.Sprintf("%s-box-%d", cr.Name, cr.Generation)
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}

	res, err := (&backup.Manager{Client: r.Client, Scheme: r.Scheme}).ReconcileOneShot(ctx, h, image, jobName, backup.Target{Owner: &cr})
	if err != nil {
		logger.Error(err, "reconcile backup job")
		_ = tdbops.PatchBackupStatus(ctx, r.Client, req.NamespacedName, func(st *tdbv1alpha1.TdbBackupStatus) {
			st.Phase = backup.PhaseFailed
			st.JobName = jobName
		})
		return ctrl.Result{}, err
	}

	if err := tdbops.PatchBackupStatus(ctx, r.Client, req.NamespacedName, func(st *tdbv1alpha1.TdbBackupStatus) {
		st.JobName = jobName
		st.Phase = res.Phase
	}); err != nil {
		return ctrl.Result{}, err
	}
	if res.Done {
		return ctrl.Result{}, nil
	}
	return tdbops.RequeueOnProgress(ctrl.Result{}), nil
}

func (r *TdbBackupReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tdbv1alpha1.TdbBackup{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
