package workload

import (
	"encoding/json"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestMergePodTemplateSpec_Resources(t *testing.T) {
	base := corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{
				Name:  "tarantool",
				Image: "img:1",
			}},
		},
	}
	overlay := corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{
				Name: "tarantool",
				Resources: corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("1Gi"),
					},
				},
			}},
		},
	}
	merged, err := MergePodTemplateSpec(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Spec.Containers) != 1 {
		t.Fatalf("containers: %d", len(merged.Spec.Containers))
	}
	if merged.Spec.Containers[0].Image != "img:1" {
		t.Fatalf("image overwritten: %q", merged.Spec.Containers[0].Image)
	}
	if merged.Spec.Containers[0].Resources.Requests.Memory().Cmp(resource.MustParse("1Gi")) != 0 {
		t.Fatalf("resources not merged: %v", merged.Spec.Containers[0].Resources.Requests)
	}
}

func TestMergePodTemplateSpec_Labels(t *testing.T) {
	base := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"a": "1"}},
	}
	overlay := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"b": "2"}},
	}
	merged, err := MergePodTemplateSpec(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Labels["a"] != "1" || merged.Labels["b"] != "2" {
		t.Fatalf("labels: %v", merged.Labels)
	}
	_, _ = json.Marshal(merged)
}
