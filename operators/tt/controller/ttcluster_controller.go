package controller

import (
	"context"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
	"tarantool-operator/pkg/sdk/edition"
)

const (
	ttClusterIndexName = "spec.clusterName"
	requeueMultiCR     = 15 * time.Second

	ttPhasePending     = "Pending"
	ttPhaseRunning     = "Running"
	ttPhaseFailed      = "Failed"
	ttPhaseProgressing = "Progressing"
)

// TtClusterReconciler runs the platform pipeline and mirrors aggregate status.
type TtClusterReconciler struct {
	client.Client
	Scheme                      *runtime.Scheme
	MaxConcurrentReconciles     int
	Edition                     edition.Registry
	Pipeline                    ClusterPipelineRunner
	DefaultJobsImage            string
	DefaultInstanceManagerImage string
	ManagedProduct              string
}

// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=ttreplicasets,verbs=get;list;watch
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors;prometheusrules,verbs=get;list;watch;create;update;patch;delete

func (r *TtClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var cluster ttv2alpha1.TtCluster
	if err := r.Get(ctx, req.NamespacedName, &cluster); err != nil {
		if apierrors.IsNotFound(err) {
			if r.Edition.EE != nil {
				r.Edition.EE.StopCluster(req.Namespace, req.Name)
			}
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	if !clusterManagedBy(&cluster, r.ManagedProduct) {
		return ctrl.Result{}, nil
	}
	pipe := r.Pipeline
	if pipe.Client == nil {
		pipe = ClusterPipelineRunner{
			Client:                      r.Client,
			Scheme:                      r.Scheme,
			Edition:                     r.Edition,
			Wiring:                      r.Pipeline.Wiring,
			DefaultJobsImage:            r.DefaultJobsImage,
			DefaultInstanceManagerImage: r.DefaultInstanceManagerImage,
		}
	}
	res, err := pipe.Reconcile(ctx, req, &cluster)
	if err != nil {
		return res, err
	}
	if !res.IsZero() {
		return res, nil
	}
	return ctrl.Result{}, nil
}

func (r *TtClusterReconciler) aggregateReplicasetStatus(ctx context.Context, req ctrl.Request, cluster *ttv2alpha1.TtCluster) error {
	var rsList ttv2alpha1.TtReplicasetList
	if err := r.List(ctx, &rsList, client.InNamespace(cluster.Namespace), client.MatchingFields{
		ttClusterIndexName: cluster.Name,
	}); err != nil {
		return err
	}
	replicaStatus := make([]commonv1.GroupReplicaStatus, 0, len(rsList.Items))
	groupReady := map[string]int32{}
	groupTotal := map[string]int32{}
	var totalReady, totalDesired int32
	for i := range rsList.Items {
		rs := &rsList.Items[i]
		replicaStatus = append(replicaStatus, commonv1.GroupReplicaStatus{
			Name:          rs.Name,
			Group:         rs.Spec.Group,
			Replicas:      rs.Spec.Replicas,
			ReadyReplicas: rs.Status.ReadyReplicas,
		})
		groupReady[rs.Spec.Group] += rs.Status.ReadyReplicas
		groupTotal[rs.Spec.Group] += rs.Spec.Replicas
		totalReady += rs.Status.ReadyReplicas
		totalDesired += rs.Spec.Replicas
	}
	groups := make([]commonv1.GroupStatus, 0, len(groupTotal))
	for g, desired := range groupTotal {
		groups = append(groups, commonv1.GroupStatus{
			Name:          g,
			Replicas:      desired,
			ReadyReplicas: groupReady[g],
		})
	}
	return r.patchTtClusterStatus(ctx, req, func(st *ttv2alpha1.TtClusterStatus) {
		st.Replicasets = replicaStatus
		st.Groups = groups
		if totalDesired > 0 && totalReady >= totalDesired && st.Phase != ttPhaseFailed {
			st.Ready = true
			setTtCondition(st, "Ready", metav1.ConditionTrue, "PodsReady", "all replicas ready", cluster.Generation)
			if st.Phase == "" || st.Phase == ttPhasePending || st.Phase == ttPhaseProgressing {
				st.Phase = ttPhaseRunning
			}
		} else if totalDesired > 0 {
			st.Ready = false
			setTtCondition(st, "Ready", metav1.ConditionFalse, "PodsNotReady", "waiting for replicas", cluster.Generation)
		}
	})
}

func (r *TtClusterReconciler) syncPublishFingerprint(ctx context.Context, req ctrl.Request, cluster *ttv2alpha1.TtCluster) error {
	if cluster.Annotations == nil {
		return nil
	}
	fp := cluster.Annotations[sdkconfig.AnnotationConfigPublished]
	if fp == "" || fp == cluster.Status.ConfigPublishFingerprint {
		return nil
	}
	return r.patchTtClusterStatus(ctx, req, func(st *ttv2alpha1.TtClusterStatus) {
		st.ConfigPublishFingerprint = fp
	})
}

func (r *TtClusterReconciler) patchTtClusterStatus(ctx context.Context, req ctrl.Request, mutate func(*ttv2alpha1.TtClusterStatus)) error {
	return retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var cur ttv2alpha1.TtCluster
		if err := r.Get(ctx, req.NamespacedName, &cur); err != nil {
			return err
		}
		base := cur.DeepCopy()
		mutate(&cur.Status)
		return r.Status().Patch(ctx, &cur, client.MergeFrom(base))
	})
}

func (r *TtClusterReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager) error {
	if r.Edition.Edition == "" {
		r.Edition = edition.NewRegistry(edition.CE, r.Client)
	}
	if r.Scheme == nil {
		r.Scheme = mgr.GetScheme()
	}
	if r.Pipeline.Edition.EE != nil {
		r.Pipeline.Edition.EE.InitWatchContext(ctx)
	}
	maxConc := r.MaxConcurrentReconciles
	if maxConc < 1 {
		maxConc = 10
	}
	builder := ctrl.NewControllerManagedBy(mgr).
		WithOptions(controller.Options{MaxConcurrentReconciles: maxConc}).
		For(&ttv2alpha1.TtCluster{}).
		Watches(&ttv2alpha1.TtReplicaset{}, handler.EnqueueRequestsFromMapFunc(r.mapReplicasetToCluster))
	for _, w := range r.Pipeline.Wiring.ExtraWatches {
		builder = builder.Watches(w.Object, handler.EnqueueRequestsFromMapFunc(w.MapFunc))
	}
	if r.Edition.EE != nil {
		if ch := r.Edition.EE.StorageEvents(); ch != nil {
			builder = builder.WatchesRawSource(source.Channel(ch, &handler.EnqueueRequestForObject{}))
		}
	}
	return builder.Complete(r)
}

func (r *TtClusterReconciler) mapReplicasetToCluster(_ context.Context, obj client.Object) []reconcile.Request {
	rs, ok := obj.(*ttv2alpha1.TtReplicaset)
	if !ok || strings.TrimSpace(rs.Spec.ClusterName) == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{
		Namespace: rs.Namespace,
		Name:      rs.Spec.ClusterName,
	}}}
}

func patchDriftCondition(st *ttv2alpha1.TtClusterStatus, drifted bool, msg string) {
	if st == nil {
		return
	}
	if drifted {
		setTtCondition(st, sdkconfig.ConditionConfigDrift, metav1.ConditionTrue, "StorageChanged", msg, 0)
		return
	}
	setTtCondition(st, sdkconfig.ConditionConfigDrift, metav1.ConditionFalse, "InSync", "configuration matches desired state", 0)
}

func setTtCondition(st *ttv2alpha1.TtClusterStatus, typ string, status metav1.ConditionStatus, reason, msg string, observedGen int64) {
	if st == nil {
		return
	}
	now := metav1.Now()
	for i := range st.Conditions {
		if st.Conditions[i].Type != typ {
			continue
		}
		st.Conditions[i].Status = status
		st.Conditions[i].Reason = reason
		st.Conditions[i].Message = msg
		st.Conditions[i].LastTransitionTime = now
		if observedGen > 0 {
			st.Conditions[i].ObservedGeneration = observedGen
		}
		return
	}
	st.Conditions = append(st.Conditions, metav1.Condition{
		Type:               typ,
		Status:             status,
		Reason:             reason,
		Message:            msg,
		LastTransitionTime: now,
		ObservedGeneration: observedGen,
	})
}

func aggregateReplicaRows(existing []commonv1.GroupReplicaStatus, ready, desired int32) []commonv1.GroupReplicaStatus {
	if len(existing) == 0 {
		return existing
	}
	_ = ready
	_ = desired
	return existing
}
