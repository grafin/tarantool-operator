package workload

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/cluster"
)

const (
	PVCRetentionRetain = "Retain"
	PVCRetentionDelete = "Delete"
)

// RetentionLabels identify PVCs owned by one cluster instance.
type RetentionLabels struct {
	AppNameKey, AppNameVal string
	InstanceKey, Instance  string
}

// EnsureFinalizer adds finalizer to obj when missing.
func EnsureFinalizer(ctx context.Context, c client.Client, obj client.Object, finalizer string) error {
	if controllerutil.ContainsFinalizer(obj, finalizer) {
		return nil
	}
	base, err := cluster.DeepCopyForPatch(obj)
	if err != nil {
		return err
	}
	controllerutil.AddFinalizer(obj, finalizer)
	if err := c.Patch(ctx, obj, client.MergeFrom(base)); err != nil {
		return fmt.Errorf("add finalizer: %w", err)
	}
	return nil
}

// ApplyPVCRetentionOnDelete strips all ownerRefs from the cluster's PVCs when
// policy is Retain. Policy Delete leaves them so GC removes the volumes.
//
// The PVCs are matched by namespace and the app and instance labels, not by
// controller. In the multi-CR layout the PVC controller is the TtReplicaset,
// so a check against the cluster object would match nothing and lose the
// data. The labels scope the list to one cluster. Single-CR PVCs are matched
// the same way.
func ApplyPVCRetentionOnDelete(ctx context.Context, c client.Client, owner client.Object, policy string, labels RetentionLabels) error {
	if policy == "" {
		policy = PVCRetentionRetain
	}
	if policy == PVCRetentionDelete {
		return nil
	}
	if labels.AppNameKey == "" || labels.InstanceKey == "" || labels.Instance == "" {
		return fmt.Errorf("retention labels incomplete")
	}
	appVal := labels.AppNameVal
	if appVal == "" {
		appVal = labels.AppNameKey
	}
	var pvcs corev1.PersistentVolumeClaimList
	if err := c.List(ctx, &pvcs, client.InNamespace(owner.GetNamespace()), client.MatchingLabels{
		labels.AppNameKey:  appVal,
		labels.InstanceKey: labels.Instance,
	}); err != nil {
		return fmt.Errorf("list PVCs for retention: %w", err)
	}
	for i := range pvcs.Items {
		pvc := &pvcs.Items[i]
		if len(pvc.OwnerReferences) == 0 {
			continue
		}
		base := pvc.DeepCopy()
		pvc.OwnerReferences = nil
		if err := c.Patch(ctx, pvc, client.MergeFrom(base)); err != nil {
			return fmt.Errorf("strip PVC ownerRef %s: %w", pvc.Name, err)
		}
	}
	return nil
}

// HandleDelete runs PVC retention and removes finalizer. Returns true when delete handling finished.
func HandleDelete(ctx context.Context, c client.Client, obj client.Object, finalizer, policy string, labels RetentionLabels) (bool, error) {
	if !controllerutil.ContainsFinalizer(obj, finalizer) {
		return true, nil
	}
	if err := ApplyPVCRetentionOnDelete(ctx, c, obj, policy, labels); err != nil {
		return false, err
	}
	base, err := cluster.DeepCopyForPatch(obj)
	if err != nil {
		return false, err
	}
	controllerutil.RemoveFinalizer(obj, finalizer)
	if err := c.Patch(ctx, obj, client.MergeFrom(base)); err != nil {
		return false, fmt.Errorf("remove finalizer: %w", err)
	}
	return true, nil
}
