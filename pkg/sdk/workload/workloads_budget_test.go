package workload

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"tarantool-operator/pkg/sdk/workload/meta"
)

func TestReconcileStorage_BudgetsRecreateAndSkipsCurrent(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(1, 2))
	cpu := resource.MustParse("100m")
	h.Plat.Storage.Resources = corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: cpu},
	}

	wantFP := WorkloadsFingerprint(h, "")
	mkPod := func(name string, replica string, cpuReq string) *corev1.Pod {
		labels := testBaseLabels("demo", RoleStorage)
		labels[LabelShard] = "0"
		labels[LabelReplica] = replica
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:            name,
				Namespace:       "ns",
				Labels:          labels,
				OwnerReferences: ownerRefs(h),
			},
			Spec: corev1.PodSpec{
				Hostname:  name,
				Subdomain: "demo-storage-0",
				Containers: []corev1.Container{{
					Name:  "tarantool",
					Image: "tarantooldb:latest",
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpuReq)},
					},
				}},
			},
		}
	}

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		h.Object,
		mkPod("demo-storage-0-1", "1", "50m"),
		mkPod("demo-storage-0-0", "0", "50m"),
	).Build()
	r := &Reconciler{Client: c, Scheme: scheme, MaxPodDeletesPerReconcile: 1}
	r.BeginWorkloadsPass()
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if !r.IsWorkloadsIncomplete() {
		t.Fatal("expected WorkloadsIncomplete after budget")
	}
	var primary corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &primary); err != nil {
		t.Fatal("primary should remain until next pass:", err)
	}
	gotCPU := primary.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU]
	if gotCPU.Equal(cpu) {
		t.Fatal("deferred primary must keep stale resources")
	}
	if primary.Annotations[AnnotationInstanceWorkloadsFP] == wantFP {
		t.Fatal("deferred primary must not get new instance FP stamp")
	}

	primary.Annotations = map[string]string{AnnotationInstanceWorkloadsFP: wantFP}
	primary.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU] = cpu
	primary.Labels[meta.LabelVShardRole] = meta.VShardRolePrimary
	primary.Labels[LabelReplica] = "0"
	if err := c.Update(context.Background(), &primary); err != nil {
		t.Fatal(err)
	}
	r2 := &Reconciler{Client: c, Scheme: scheme}
	r2.BeginWorkloadsPass()
	if err := r2.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &primary); err != nil {
		t.Fatal(err)
	}
	if !primary.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU].Equal(cpu) {
		t.Fatal("stamped current primary must be left alone")
	}
}

func TestReconcileStorage_StampsInstanceFPOnCreate(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	want := WorkloadsFingerprint(h, "")
	if pod.Annotations[AnnotationInstanceWorkloadsFP] != want {
		t.Fatalf("instance FP=%q want %q", pod.Annotations[AnnotationInstanceWorkloadsFP], want)
	}
}
