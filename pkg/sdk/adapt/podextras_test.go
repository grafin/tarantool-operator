package adapt_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	"tarantool-operator/pkg/sdk/adapt"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestPodExtras_copiesSlices(t *testing.T) {
	t.Parallel()
	in := commonv1.PodExtrasSpec{
		InitContainers: []corev1.Container{{Name: "init"}},
		Containers:     []corev1.Container{{Name: "side"}},
		Volumes:        []corev1.Volume{{Name: "v"}},
		VolumeMounts:   []corev1.VolumeMount{{Name: "v", MountPath: "/x"}},
		Env:            []corev1.EnvVar{{Name: "K", Value: "V"}},
	}
	out := adapt.PodExtras(in)
	if len(out.InitContainers) != 1 || out.InitContainers[0].Name != "init" {
		t.Fatalf("init: %+v", out.InitContainers)
	}
	in.InitContainers[0].Name = "mutated"
	if out.InitContainers[0].Name != "init" {
		t.Fatal("InitContainers must be deep-copied")
	}
}

func TestPodExtrasFields_empty(t *testing.T) {
	t.Parallel()
	out := adapt.PodExtrasFields(nil, nil, nil, nil, nil)
	if len(out.Containers) != 0 || len(out.Env) != 0 {
		t.Fatalf("expected empty extras, got %+v", out)
	}
}

func TestPodExtrasFields_wiresFields(t *testing.T) {
	t.Parallel()
	out := adapt.PodExtrasFields(
		[]corev1.Container{{Name: "i"}},
		[]corev1.Container{{Name: "c"}},
		nil,
		[]corev1.VolumeMount{{Name: "m", MountPath: "/m"}},
		[]corev1.EnvVar{{Name: "E"}},
	)
	if out.InitContainers[0].Name != "i" || out.Containers[0].Name != "c" {
		t.Fatalf("%+v", out)
	}
	if len(out.VolumeMounts) != 1 || len(out.Env) != 1 {
		t.Fatal("mounts/env")
	}
}
