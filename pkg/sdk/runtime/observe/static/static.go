// Package static implements CE topology observation from Kubernetes pods.
package static

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"tarantool-operator/pkg/sdk/cluster"
	sdkdiscovery "tarantool-operator/pkg/sdk/discovery"
	"tarantool-operator/pkg/sdk/runtime/observe"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// Observer classifies Running storage/router pods (CE / file mode).
type Observer struct {
	Client client.Client
}

func (o *Observer) Snapshot(ctx context.Context, h *cluster.Handle) (observe.Snapshot, error) {
	if o == nil || o.Client == nil || h == nil {
		return observe.Snapshot{}, nil
	}
	var pods corev1.PodList
	ls := h.Labels
	if ls.AppNameKey == "" {
		ls = meta.DefaultLabelScheme()
	}
	if err := o.Client.List(ctx, &pods, client.InNamespace(h.Namespace()), client.MatchingLabels{
		ls.AppNameKey:  ls.AppNameVal,
		ls.InstanceKey: h.Instance(),
	}); err != nil {
		return observe.Snapshot{}, err
	}
	running := make([]corev1.Pod, 0, len(pods.Items))
	for i := range pods.Items {
		p := pods.Items[i]
		if h.Object.GetUID() != "" && !metav1.IsControlledBy(&p, h.Object) {
			continue
		}
		if p.Status.Phase != corev1.PodRunning {
			continue
		}
		role := p.Labels[meta.LabelRole]
		if role != meta.RoleStorage && role != meta.RoleRouter {
			continue
		}
		running = append(running, p)
	}
	return observe.Snapshot{Instances: sdkdiscovery.InstancesFromPods(running)}, nil
}

// EnsureWatch is a no-op for static observation (CE).
func (o *Observer) EnsureWatch(_ context.Context, _ string, _ func()) error {
	return nil
}
