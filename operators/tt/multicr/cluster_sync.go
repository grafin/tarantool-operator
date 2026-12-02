package multicr

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
)

// MapTtClusterToProduct enqueues the product cluster with the same name/namespace as TtCluster.
func MapTtClusterToProduct(_ context.Context, obj client.Object) []reconcile.Request {
	tt, ok := obj.(*ttv2alpha1.TtCluster)
	if !ok || tt == nil {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{
		Namespace: tt.Namespace,
		Name:      tt.Name,
	}}}
}

// ReconcileFinalizer adds or removes finalizer. proceed=false when the object was patched and reconcile should stop.
func ReconcileFinalizer(ctx context.Context, c client.Client, obj client.Object, finalizer string) (bool, error) {
	if obj.GetDeletionTimestamp() != nil && !obj.GetDeletionTimestamp().IsZero() {
		if controllerutil.ContainsFinalizer(obj, finalizer) {
			controllerutil.RemoveFinalizer(obj, finalizer)
			if err := c.Update(ctx, obj); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	if !controllerutil.ContainsFinalizer(obj, finalizer) {
		controllerutil.AddFinalizer(obj, finalizer)
		if err := c.Update(ctx, obj); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

// TtStatusFields is the platform status mirrored into product cluster CRs.
type TtStatusFields struct {
	Phase                    string
	Ready                    bool
	ConfigPublishFingerprint string
	Groups                   []commonv1.GroupStatus
	Replicasets              []commonv1.GroupReplicaStatus
	Conditions               []metav1.Condition
}

// MirrorTtClusterStatus copies aggregate status from TtCluster.
func MirrorTtClusterStatus(tt *ttv2alpha1.TtCluster) TtStatusFields {
	if tt == nil {
		return TtStatusFields{}
	}
	fp := tt.Status.ConfigPublishFingerprint
	if fp == "" && tt.Annotations != nil {
		fp = tt.Annotations[sdkconfig.AnnotationConfigPublished]
	}
	return TtStatusFields{
		Phase:                    tt.Status.Phase,
		Ready:                    tt.Status.Ready,
		ConfigPublishFingerprint: fp,
		Groups:                   tt.Status.Groups,
		Replicasets:              tt.Status.Replicasets,
		Conditions:               append([]metav1.Condition(nil), tt.Status.Conditions...),
	}
}

// GetTtCluster loads the platform cluster for a product cluster request.
func GetTtCluster(ctx context.Context, c client.Client, req ctrl.Request) (*ttv2alpha1.TtCluster, error) {
	var tt ttv2alpha1.TtCluster
	if err := c.Get(ctx, req.NamespacedName, &tt); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &tt, nil
}
