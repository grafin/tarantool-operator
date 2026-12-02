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
)

// TqeRoutersReconciler syncs TqeRouters → TtReplicaset CRs (routers-NNN).
type TqeRoutersReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters/scale,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch

func (r *TqeRoutersReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var routers tqev1.TqeRouters
	return multicr.ReconcileGroup(ctx, r.Client, r.Scheme, req, &routers, r.syncRouters)
}

func (r *TqeRoutersReconciler) syncRouters(
	ctx context.Context,
	c client.Client,
	scheme *runtime.Scheme,
	req ctrl.Request,
	routers *tqev1.TqeRouters,
) (ctrl.Result, error) {
	return multicr.ReconcileRouterGroup(ctx, c, scheme, req, routers, multicr.PlatformLabels(), tqeRouterHooks)
}

func (r *TqeRoutersReconciler) SetupWithManager(_ context.Context, mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&tqev1.TqeRouters{}).
		Watches(&ttv2alpha1.TtReplicaset{}, handler.EnqueueRequestsFromMapFunc(multicr.MapReplicasetToProductGroup(multicr.PlatformLabels()))).
		Complete(r)
}

var tqeRouterHooks = multicr.RouterGroupHooks{
	ClusterName: func(obj client.Object) string {
		routers, ok := multicr.ObjectAs[*tqev1.TqeRouters](obj)
		if !ok {
			return ""
		}
		return routers.Spec.ClusterName
	},
	Replicas: func(obj client.Object) int32 {
		routers, ok := multicr.ObjectAs[*tqev1.TqeRouters](obj)
		if !ok {
			return 0
		}
		return routers.Spec.Replicas
	},
	ReplicasetSpec: func(group client.Object, _ string) ttv2alpha1.TtReplicasetSpec {
		routers, ok := multicr.ObjectAs[*tqev1.TqeRouters](group)
		if !ok {
			return ttv2alpha1.TtReplicasetSpec{}
		}
		return multicr.RouterReplicasetSpec(multicr.NewGroupReplicasetFields(
			routers.Spec.ClusterName,
			routers.Name,
			0,
			routers.Spec.Config,
			routers.Spec.InstanceConfigs,
			routers.Spec.PodTemplate,
		))
	},
	PatchStatus: patchTqeRoutersStatus,
}

func patchTqeRoutersStatus(ctx context.Context, c client.Client, req ctrl.Request, _ client.Object, ready int32) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur tqev1.TqeRouters
		if err := c.Get(ctx, req.NamespacedName, &cur); err != nil {
			return err
		}
		base := cur.DeepCopy()
		cur.Status.Replicas = cur.Spec.Replicas
		cur.Status.ReadyReplicas = ready
		return c.Status().Patch(ctx, &cur, client.MergeFrom(base))
	})
}
