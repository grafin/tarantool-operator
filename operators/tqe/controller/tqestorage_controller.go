package controller

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	"tarantool-operator/operators/tt/multicr"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TqeStorageReconciler syncs TqeStorage → TtReplicaset CRs.
type TqeStorageReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages/scale,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch

func (r *TqeStorageReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var storage tqev1.TqeStorage
	return multicr.ReconcileGroup(ctx, r.Client, r.Scheme, req, &storage, r.syncStorage)
}

func (r *TqeStorageReconciler) syncStorage(
	ctx context.Context,
	c client.Client,
	scheme *runtime.Scheme,
	req ctrl.Request,
	storage *tqev1.TqeStorage,
) (ctrl.Result, error) {
	return multicr.ReconcileStorageGroup(ctx, c, scheme, req, storage, multicr.PlatformLabels(), tqeStorageHooks)
}

func (r *TqeStorageReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tqev1.TqeStorage{}).
		Watches(&ttv2alpha1.TtReplicaset{}, handler.EnqueueRequestsFromMapFunc(multicr.MapReplicasetToProductGroup(multicr.PlatformLabels()))).
		Complete(r)
}

var tqeStorageHooks = multicr.StorageGroupHooks{
	ClusterName: func(obj client.Object) string {
		storage, ok := multicr.ObjectAs[*tqev1.TqeStorage](obj)
		if !ok {
			return ""
		}
		return storage.Spec.ClusterName
	},
	Replicasets: func(obj client.Object) int32 {
		storage, ok := multicr.ObjectAs[*tqev1.TqeStorage](obj)
		if !ok {
			return 0
		}
		return storage.Spec.Replicasets
	},
	Replicas: func(obj client.Object) int32 {
		storage, ok := multicr.ObjectAs[*tqev1.TqeStorage](obj)
		if !ok {
			return 0
		}
		return storage.Spec.Replicas
	},
	ScaleDownPolicy: func(obj client.Object) commonv1.ScaleDownPolicy {
		storage, ok := multicr.ObjectAs[*tqev1.TqeStorage](obj)
		if !ok {
			return ""
		}
		return storage.Spec.ScaleDownPolicy
	},
	ReplicasetSpec: func(group client.Object, rsName string) ttv2alpha1.TtReplicasetSpec {
		storage, ok := multicr.ObjectAs[*tqev1.TqeStorage](group)
		if !ok {
			return ttv2alpha1.TtReplicasetSpec{}
		}
		return multicr.StorageReplicasetSpec(multicr.NewGroupReplicasetFields(
			storage.Spec.ClusterName,
			storage.Name,
			storage.Spec.Replicas,
			storage.Spec.Config,
			storage.Spec.InstanceConfigs,
			storage.Spec.PodTemplate,
		), rsName, storage.Spec.ReplicasetConfigs)
	},
	PatchStatus: patchTqeStorageStatus,
}

func patchTqeStorageStatus(ctx context.Context, c client.Client, req ctrl.Request, _ client.Object, ready int32) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur tqev1.TqeStorage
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
