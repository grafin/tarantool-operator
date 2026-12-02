package workload

import (
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
)

// MergePodTemplateSpec applies a Kubernetes strategic merge patch (RFC §2 podTemplate).
func MergePodTemplateSpec(base, overlay corev1.PodTemplateSpec) (corev1.PodTemplateSpec, error) {
	if overlay.ObjectMeta.Labels == nil && overlay.ObjectMeta.Annotations == nil &&
		overlay.Spec.Containers == nil && overlay.Spec.InitContainers == nil &&
		overlay.Spec.Volumes == nil &&
		overlay.Spec.Affinity == nil && overlay.Spec.NodeSelector == nil &&
		overlay.Spec.Tolerations == nil && overlay.Spec.SecurityContext == nil {
		return base, nil
	}
	baseBytes, err := json.Marshal(base)
	if err != nil {
		return base, fmt.Errorf("marshal base pod template: %w", err)
	}
	overlayBytes, err := json.Marshal(overlay)
	if err != nil {
		return base, fmt.Errorf("marshal overlay pod template: %w", err)
	}
	merged, err := strategicpatch.StrategicMergePatch(baseBytes, overlayBytes, corev1.PodTemplateSpec{})
	if err != nil {
		return base, fmt.Errorf("strategic merge pod template: %w", err)
	}
	var out corev1.PodTemplateSpec
	if err := json.Unmarshal(merged, &out); err != nil {
		return base, fmt.Errorf("unmarshal merged pod template: %w", err)
	}
	return out, nil
}

// ApplyPodTemplateOverlay merges overlay onto pod (spec + labels/annotations).
func ApplyPodTemplateOverlay(pod *corev1.Pod, overlay *corev1.PodTemplateSpec) error {
	if pod == nil || overlay == nil {
		return nil
	}
	baseMeta := *pod.ObjectMeta.DeepCopy()
	base := corev1.PodTemplateSpec{
		ObjectMeta: baseMeta,
		Spec:       *pod.Spec.DeepCopy(),
	}
	merged, err := MergePodTemplateSpec(base, *overlay)
	if err != nil {
		return err
	}
	if merged.Labels != nil {
		if pod.Labels == nil {
			pod.Labels = map[string]string{}
		}
		for k, v := range merged.Labels {
			pod.Labels[k] = v
		}
	}
	if merged.Annotations != nil {
		if pod.Annotations == nil {
			pod.Annotations = map[string]string{}
		}
		for k, v := range merged.Annotations {
			pod.Annotations[k] = v
		}
	}
	pod.Spec = merged.Spec
	return nil
}
