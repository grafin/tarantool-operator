package controller

import (
	"context"
	"fmt"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsops "tarantool-operator/operators/tcs/internal/ops"
	"tarantool-operator/pkg/sdk/backup"
)

type TcsBackupReconciler struct {
	OpsReconciler
}

// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsbackups,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsbackups/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete

func (r *TcsBackupReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("tcsbackup", req.NamespacedName)

	var cr tcsv1.TcsBackup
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
		return ctrl.Result{RequeueAfter: tcsops.RequeueAfter}, nil
	}

	h.Ops.Backup = tcsops.BackupSpecFromOneShot(&cr)
	image := r.JobsImage(h)
	jobName := fmt.Sprintf("%s-box-%d", cr.Name, cr.Generation)
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}

	res, err := (&backup.Manager{Client: r.Client, Scheme: r.Scheme}).ReconcileOneShot(ctx, h, image, jobName, backup.Target{Owner: &cr})
	if err != nil {
		logger.Error(err, "reconcile backup job")
		_ = tcsops.PatchBackupStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsBackupStatus) {
			st.Phase = backup.PhaseFailed
			st.JobName = jobName
		})
		return ctrl.Result{}, err
	}

	if err := tcsops.PatchBackupStatus(ctx, r.Client, req.NamespacedName, func(st *tcsv1.TcsBackupStatus) {
		st.JobName = jobName
		st.Phase = res.Phase
	}); err != nil {
		return ctrl.Result{}, err
	}
	if res.Done {
		return ctrl.Result{}, nil
	}
	return tcsops.RequeueOnProgress(ctrl.Result{}), nil
}

func (r *TcsBackupReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tcsv1.TcsBackup{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
