package ops

import (
	"context"
	"fmt"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tcsadapt "tarantool-operator/operators/tcs/adapt"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload"
)

const RequeueAfter = 15 * time.Second

type Reconciler struct {
	client.Client
	Scheme           *runtime.Scheme
	DefaultJobsImage string
}

func NewReconciler(mgr ctrl.Manager, jobsImage string) Reconciler {
	return Reconciler{
		Client:           mgr.GetClient(),
		Scheme:           mgr.GetScheme(),
		DefaultJobsImage: jobsImage,
	}
}

func (r *Reconciler) LoadHandle(ctx context.Context, clusterName, ns string) (*sdkcluster.Handle, error) {
	_, h, err := tcsadapt.OpsHandle(ctx, r.Client, ns, clusterName)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("TtCluster %q not found", clusterName)
		}
		return nil, err
	}
	if h == nil {
		return nil, fmt.Errorf("cluster graph incomplete")
	}
	return h, nil
}

func (r *Reconciler) JobsImage(h *sdkcluster.Handle) string {
	return workload.ResolveJobsImage(h, r.DefaultJobsImage)
}

func BackupSpecFromOneShot(b *tcsv1.TcsBackup) sdktypes.BackupSpec {
	return sdkadapt.OneShotBackupSpec(b.Spec.Destination, b.Spec.S3SecretRef)
}

func RestoreSpecFromCR(restore *tcsv1.TcsRestore) sdktypes.RestoreSpec {
	return sdktypes.RestoreSpec{
		Enabled:     true,
		Destination: strings.TrimSpace(restore.Spec.Destination),
		S3SecretRef: strings.TrimSpace(restore.Spec.S3SecretRef),
		Archive:     strings.TrimSpace(restore.Spec.Archive),
		Kind:        strings.TrimSpace(restore.Spec.Kind),
		IncludeWal:  restore.Spec.IncludeWal,
	}
}

func PatchBackupStatus(ctx context.Context, c client.Client, req types.NamespacedName, mutate func(*tcsv1.TcsBackupStatus)) error {
	return patchObjectStatus(ctx, c, req, func() *tcsv1.TcsBackup { return &tcsv1.TcsBackup{} }, func(cur *tcsv1.TcsBackup) {
		mutate(&cur.Status)
	})
}

func PatchRestoreStatus(ctx context.Context, c client.Client, req types.NamespacedName, mutate func(*tcsv1.TcsRestoreStatus)) error {
	return patchObjectStatus(ctx, c, req, func() *tcsv1.TcsRestore { return &tcsv1.TcsRestore{} }, func(cur *tcsv1.TcsRestore) {
		mutate(&cur.Status)
	})
}

func patchObjectStatus[T client.Object](ctx context.Context, c client.Client, req types.NamespacedName, factory func() T, mutate func(T)) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		cur := factory()
		if err := c.Get(ctx, req, cur); err != nil {
			return err
		}
		base, ok := cur.DeepCopyObject().(T)
		if !ok {
			return fmt.Errorf("status patch: unexpected object type %T", cur)
		}
		mutate(cur)
		return c.Status().Patch(ctx, cur, client.MergeFrom(base))
	})
}

func RequeueOnProgress(res ctrl.Result) ctrl.Result {
	if res.IsZero() {
		return ctrl.Result{RequeueAfter: RequeueAfter}
	}
	return res
}
