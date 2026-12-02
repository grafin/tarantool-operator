package controller

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"

	tqeadapt "tarantool-operator/operators/tqe/adapt"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	tqesync "tarantool-operator/operators/tqe/internal/sync"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	"tarantool-operator/operators/tt/multicr"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/platform"
)

const tqeClusterFinalizer = "queue.dataplatform.vk.team/tqecluster-finalizer"

// TqeClusterReconciler syncs TqeCluster → TtCluster and mirrors platform status.
type TqeClusterReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqeclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqeclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqeclusters/finalizers,verbs=update
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages,verbs=get;update;patch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods;services;persistentvolumeclaims;configmaps;events,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=batch,resources=jobs;cronjobs,verbs=get;list;watch;create;update;patch;delete

func (r *TqeClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("tqecluster", req.NamespacedName)

	var tqe tqev1.TqeCluster
	if err := r.Get(ctx, req.NamespacedName, &tqe); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if proceed, err := multicr.ReconcileFinalizer(ctx, r.Client, &tqe, tqeClusterFinalizer); err != nil || !proceed {
		return ctrl.Result{}, err
	}

	if err := r.ensureTtCluster(ctx, &tqe); err != nil {
		logger.Error(err, "ensure TtCluster")
		_ = r.patchStatus(ctx, req, func(st *tqev1.TqeClusterStatus) {
			st.Phase = tqev1.PhaseFailed
			st.Ready = false
		})
		return ctrl.Result{}, err
	}

	if err := tqesync.ProductGroupsFromConfig(ctx, r.Client, &tqe); err != nil {
		logger.Error(err, "sync topology from config")
		return ctrl.Result{}, err
	}

	if err := r.syncStatusFromTt(ctx, req); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *TqeClusterReconciler) ensureTtCluster(ctx context.Context, tqe *tqev1.TqeCluster) error {
	tt := &ttv2alpha1.TtCluster{
		ObjectMeta: k8sbuild.ObjectMeta(tqe.Name, tqe.Namespace, multicr.ClusterLabelMap(multicr.PlatformLabels(), tqe.Name, "")),
	}
	wantSpec := ttv2alpha1.TtClusterSpec{
		CredentialsSecret: tqe.Spec.CredentialsSecret,
		ConfigDelivery:    commonv1.ConfigDeliverySpec{Type: "file"},
		Config:            tqe.Spec.Config,
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, tt, func() error {
		if tt.Labels == nil {
			tt.Labels = map[string]string{}
		}
		tt.Labels[platform.LabelClusterName] = tqe.Name
		if tt.Annotations == nil {
			tt.Annotations = map[string]string{}
		}
		tt.Annotations[tqeadapt.AnnotationProduct] = tqeadapt.ProductTQE
		tt.Spec = wantSpec
		return controllerutil.SetControllerReference(tqe, tt, r.Scheme)
	})
	if err != nil {
		return fmt.Errorf("ensure TtCluster %s/%s: %w", tqe.Namespace, tqe.Name, err)
	}
	return nil
}

func (r *TqeClusterReconciler) syncStatusFromTt(ctx context.Context, req ctrl.Request) error {
	tt, err := multicr.GetTtCluster(ctx, r.Client, req)
	if err != nil || tt == nil {
		return err
	}
	mirrored := multicr.MirrorTtClusterStatus(tt)
	return r.patchStatus(ctx, req, func(st *tqev1.TqeClusterStatus) {
		st.Phase = mirrored.Phase
		st.Ready = mirrored.Ready
		st.ConfigPublishFingerprint = mirrored.ConfigPublishFingerprint
		st.Groups = mirrored.Groups
		platform.CopyConditions(&st.Conditions, mirrored.Conditions)
	})
}

func (r *TqeClusterReconciler) patchStatus(ctx context.Context, req ctrl.Request, mutate func(*tqev1.TqeClusterStatus)) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur tqev1.TqeCluster
		if err := r.Get(ctx, req.NamespacedName, &cur); err != nil {
			return err
		}
		base := cur.DeepCopy()
		mutate(&cur.Status)
		return r.Status().Patch(ctx, &cur, client.MergeFrom(base))
	})
}

func (r *TqeClusterReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tqev1.TqeCluster{}).
		Owns(&ttv2alpha1.TtCluster{}).
		Watches(&ttv2alpha1.TtCluster{}, handler.EnqueueRequestsFromMapFunc(multicr.MapTtClusterToProduct)).
		Complete(r)
}
