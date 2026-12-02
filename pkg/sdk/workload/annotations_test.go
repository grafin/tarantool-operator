package workload

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestAnnotationsHelpers(t *testing.T) {
	t.Parallel()
	if isOperatorManagedAnnotation(platform.Domain+"/x") != true {
		t.Fatal("managed")
	}
	if isOperatorManagedAnnotation("user.io/x") {
		t.Fatal("user")
	}
	if filterUserAnnotations(nil) != nil {
		t.Fatal("nil")
	}
	filtered := filterUserAnnotations(map[string]string{
		"user.io/a":               "1",
		platform.Domain + "/skip": "x",
	})
	if len(filtered) != 1 || filtered["user.io/a"] != "1" {
		t.Fatalf("%v", filtered)
	}
	if filterUserAnnotations(map[string]string{platform.Domain + "/only": "1"}) != nil {
		t.Fatal("all filtered")
	}

	h := &cluster.Handle{Plat: sdktypes.PlatformSpec{
		Storage: sdktypes.RolePodSpec{
			TemplateAnnotations: map[string]string{"user.io/s": "1", platform.Domain + "/x": "no"},
			ShardTemplateAnnots: map[string]map[string]string{
				"0": {"user.io/shard": "0"},
			},
		},
		Router: sdktypes.RolePodSpec{TemplateAnnotations: map[string]string{"user.io/r": "1"}},
		Etcd:   sdktypes.EtcdRuntime{PodAnnotations: map[string]string{"user.io/e": "1"}},
		TCM:    sdktypes.TCMSpec{TemplateAnnotations: map[string]string{"user.io/t": "1"}},
	}}
	if platformAnnotationsForRole(nil, RoleStorage) != nil {
		t.Fatal("nil h")
	}
	for _, role := range []string{RoleStorage, RoleRouter, RoleEtcd, RoleTCM} {
		if platformAnnotationsForRole(h, role) == nil {
			t.Fatalf("role %s", role)
		}
	}
	anns := storageAnnotations(h, 0)
	if anns["user.io/s"] != "1" || anns["user.io/shard"] != "0" {
		t.Fatalf("%v", anns)
	}
	applyStorageShardTemplateAnnotations(nil, nil, 0)
	pod := &corev1.Pod{}
	applyPodTemplateAnnotations(nil, anns)
	applyPodTemplateAnnotations(pod, anns)
	if pod.Annotations["user.io/s"] != "1" {
		t.Fatal(pod.Annotations)
	}
	if annotationsFingerprint(nil) != "" {
		t.Fatal("empty fp")
	}
	fp := annotationsFingerprint(map[string]string{"b": "2", "a": "1"})
	if fp == "" || fp != annotationsFingerprint(map[string]string{"a": "1", "b": "2"}) {
		t.Fatal(fp)
	}
	if roleAnnotationsFingerprint(nil) != "" {
		t.Fatal("nil")
	}
	if roleAnnotationsFingerprint(h) == "" {
		t.Fatal("expected fp")
	}
}

func TestSyncPodAnnotations(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.syncPodAnnotations(context.Background(), pod, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.syncPodAnnotations(context.Background(), pod, map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	if pod.Annotations["k"] != "v" {
		t.Fatal(pod.Annotations)
	}
	if err := r.syncPodAnnotations(context.Background(), pod, map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}
}
