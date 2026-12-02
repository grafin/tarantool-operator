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

	tcsadapt "tarantool-operator/operators/tcs/adapt"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcssync "tarantool-operator/operators/tcs/internal/sync"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	"tarantool-operator/operators/tt/multicr"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/platform"
)

const tcsClusterFinalizer = "columnstore.dataplatform.vk.team/tcscluster-finalizer"

// TcsClusterReconciler syncs TcsCluster → TtCluster and mirrors platform status.
type TcsClusterReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsclusters/finalizers,verbs=update
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods;services;persistentvolumeclaims;configmaps;events,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=batch,resources=jobs;cronjobs,verbs=get;list;watch;create;update;patch;delete

func (r *TcsClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("tcscluster", req.NamespacedName)

	var tcs tcsv1.TcsCluster
	if err := r.Get(ctx, req.NamespacedName, &tcs); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if proceed, err := multicr.ReconcileFinalizer(ctx, r.Client, &tcs, tcsClusterFinalizer); err != nil || !proceed {
		return ctrl.Result{}, err
	}

	if err := r.ensureTtCluster(ctx, &tcs); err != nil {
		logger.Error(err, "ensure TtCluster")
		_ = r.patchStatus(ctx, req, func(st *tcsv1.TcsClusterStatus) {
			st.Phase = tcsv1.PhaseFailed
			st.Ready = false
		})
		return ctrl.Result{}, err
	}

	if err := tcssync.ProductGroupsFromConfig(ctx, r.Client, &tcs); err != nil {
		logger.Error(err, "sync topology from config")
		return ctrl.Result{}, err
	}

	if err := r.syncStatusFromTt(ctx, req); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *TcsClusterReconciler) ensureTtCluster(ctx context.Context, tcs *tcsv1.TcsCluster) error {
	tt := &ttv2alpha1.TtCluster{
		ObjectMeta: k8sbuild.ObjectMeta(tcs.Name, tcs.Namespace, multicr.ClusterLabelMap(multicr.PlatformLabels(), tcs.Name, "")),
	}
	wantSpec := ttv2alpha1.TtClusterSpec{
		CredentialsSecret: tcs.Spec.CredentialsSecret,
		ConfigDelivery:    commonv1.ConfigDeliverySpec{Type: "file"},
		Config:            tcs.Spec.Config,
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, tt, func() error {
		if tt.Labels == nil {
			tt.Labels = map[string]string{}
		}
		tt.Labels[platform.LabelClusterName] = tcs.Name
		if tt.Annotations == nil {
			tt.Annotations = map[string]string{}
		}
		tt.Annotations[tcsadapt.AnnotationProduct] = tcsadapt.ProductTCS
		tt.Spec = wantSpec
		return controllerutil.SetControllerReference(tcs, tt, r.Scheme)
	})
	if err != nil {
		return fmt.Errorf("ensure TtCluster %s/%s: %w", tcs.Namespace, tcs.Name, err)
	}
	return nil
}

func (r *TcsClusterReconciler) syncStatusFromTt(ctx context.Context, req ctrl.Request) error {
	tt, err := multicr.GetTtCluster(ctx, r.Client, req)
	if err != nil || tt == nil {
		return err
	}
	mirrored := multicr.MirrorTtClusterStatus(tt)
	return r.patchStatus(ctx, req, func(st *tcsv1.TcsClusterStatus) {
		st.Phase = mirrored.Phase
		st.Ready = mirrored.Ready
		st.ConfigPublishFingerprint = mirrored.ConfigPublishFingerprint
		st.Groups = mirrored.Groups
		platform.CopyConditions(&st.Conditions, mirrored.Conditions)
	})
}

func (r *TcsClusterReconciler) patchStatus(ctx context.Context, req ctrl.Request, mutate func(*tcsv1.TcsClusterStatus)) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur tcsv1.TcsCluster
		if err := r.Get(ctx, req.NamespacedName, &cur); err != nil {
			return err
		}
		base := cur.DeepCopy()
		mutate(&cur.Status)
		return r.Status().Patch(ctx, &cur, client.MergeFrom(base))
	})
}

func (r *TcsClusterReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tcsv1.TcsCluster{}).
		Owns(&ttv2alpha1.TtCluster{}).
		Watches(&ttv2alpha1.TtCluster{}, handler.EnqueueRequestsFromMapFunc(multicr.MapTtClusterToProduct)).
		Complete(r)
}
