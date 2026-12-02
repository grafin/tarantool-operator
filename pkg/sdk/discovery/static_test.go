package discovery

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	godiscovery "github.com/tarantool/go-discovery"
	"tarantool-operator/pkg/sdk/workload/meta"
)

func TestInstancesFromPods(t *testing.T) {
	pods := []corev1.Pod{{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "storages-001-0",
			Namespace: "ns",
			Labels: map[string]string{
				meta.LabelRole:  meta.RoleStorage,
				meta.LabelShard: "storages-001",
			},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
		Spec:   corev1.PodSpec{Subdomain: "storages-001"},
	}}
	inst := InstancesFromPods(pods)
	if len(inst) != 1 {
		t.Fatalf("len=%d", len(inst))
	}
	if inst[0].Group != "storages" || inst[0].Replicaset != "storages-001" {
		t.Fatalf("%+v", inst[0])
	}
	if inst[0].URI[0] != "storages-001-0.storages-001.ns.svc.cluster.local:3301" {
		t.Fatalf("uri %q", inst[0].URI[0])
	}
}

func TestInstanceFromPod_primaryByLabel(t *testing.T) {
	t.Parallel()
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "storages-001-0", Namespace: "ns",
			Labels: map[string]string{
				meta.LabelRole:       meta.RoleStorage,
				meta.LabelShard:      "storages-001",
				meta.LabelVShardRole: meta.VShardRolePrimary,
			},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
		Spec:   corev1.PodSpec{Subdomain: "storages-001"},
	}
	inst, err := InstanceFromPod(pod)
	if err != nil {
		t.Fatal(err)
	}
	if inst.Mode != godiscovery.ModeRW {
		t.Fatalf("mode=%v", inst.Mode)
	}
}

func TestInstanceFromPod_skipsNonRunning(t *testing.T) {
	t.Parallel()
	pods := []corev1.Pod{{
		ObjectMeta: metav1.ObjectMeta{
			Name: "x", Labels: map[string]string{meta.LabelRole: meta.RoleStorage, meta.LabelShard: "s-001"},
		},
		Status: corev1.PodStatus{Phase: corev1.PodPending},
	}}
	if len(InstancesFromPods(pods)) != 0 {
		t.Fatal("pending pod must be skipped")
	}
}

func TestInstanceFromPod_unsupportedRole(t *testing.T) {
	t.Parallel()
	_, err := InstanceFromPod(corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "x", Labels: map[string]string{meta.LabelRole: "etcd"}},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
