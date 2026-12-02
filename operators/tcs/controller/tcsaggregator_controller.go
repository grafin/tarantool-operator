package controller

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	"tarantool-operator/operators/tt/multicr"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TcsAggregatorReconciler syncs TcsAggregator → TtReplicaset CRs.
type TcsAggregatorReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators/scale,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch

func (r *TcsAggregatorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var agg tcsv1.TcsAggregator
	return multicr.ReconcileGroup(ctx, r.Client, r.Scheme, req, &agg, r.syncAggregator)
}

func (r *TcsAggregatorReconciler) syncAggregator(
	ctx context.Context,
	c client.Client,
	scheme *runtime.Scheme,
	req ctrl.Request,
	agg *tcsv1.TcsAggregator,
) (ctrl.Result, error) {
	return multicr.ReconcileStorageGroup(ctx, c, scheme, req, agg, multicr.PlatformLabels(), tcsAggregatorHooks)
}

func (r *TcsAggregatorReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tcsv1.TcsAggregator{}).
		Watches(&ttv2alpha1.TtReplicaset{}, handler.EnqueueRequestsFromMapFunc(multicr.MapReplicasetToProductGroup(multicr.PlatformLabels()))).
		Complete(r)
}

var tcsAggregatorHooks = multicr.StorageGroupHooks{
	ClusterName: func(obj client.Object) string {
		agg, ok := multicr.ObjectAs[*tcsv1.TcsAggregator](obj)
		if !ok {
			return ""
		}
		return agg.Spec.ClusterName
	},
	Replicasets: func(obj client.Object) int32 {
		agg, ok := multicr.ObjectAs[*tcsv1.TcsAggregator](obj)
		if !ok {
			return 0
		}
		return agg.Spec.Replicasets
	},
	Replicas: func(obj client.Object) int32 {
		agg, ok := multicr.ObjectAs[*tcsv1.TcsAggregator](obj)
		if !ok {
			return 0
		}
		return agg.Spec.Replicas
	},
	ScaleDownPolicy: func(obj client.Object) commonv1.ScaleDownPolicy {
		agg, ok := multicr.ObjectAs[*tcsv1.TcsAggregator](obj)
		if !ok {
			return ""
		}
		return agg.Spec.ScaleDownPolicy
	},
	ReplicasetSpec: func(group client.Object, rsName string) ttv2alpha1.TtReplicasetSpec {
		agg, ok := multicr.ObjectAs[*tcsv1.TcsAggregator](group)
		if !ok {
			return ttv2alpha1.TtReplicasetSpec{}
		}
		return multicr.StorageReplicasetSpec(multicr.NewGroupReplicasetFields(
			agg.Spec.ClusterName,
			agg.Name,
			agg.Spec.Replicas,
			agg.Spec.Config,
			agg.Spec.InstanceConfigs,
			agg.Spec.PodTemplate,
		), rsName, agg.Spec.ReplicasetConfigs)
	},
	PatchStatus: patchTcsAggregatorStatus,
}

func patchTcsAggregatorStatus(ctx context.Context, c client.Client, req ctrl.Request, _ client.Object, ready int32) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur tcsv1.TcsAggregator
		if err := c.Get(ctx, req.NamespacedName, &cur); err != nil {
			return err
		}
		base := cur.DeepCopy()
		cur.Status.Replicasets = cur.Spec.Replicasets
		cur.Status.Replicas = cur.Spec.Replicas
		cur.Status.ReadyReplicas = ready
		return c.Status().Patch(ctx, &cur, client.MergeFrom(base))
	})
}
