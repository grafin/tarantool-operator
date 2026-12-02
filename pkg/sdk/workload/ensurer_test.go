package workload

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// Merged from k8s_contract_test.go
// Footguns that burned us on the stand:
//  1. Toleration.operator is case-sensitive (Equal|Exists). Chart typo "equal" → Pod admission fails.
//  2. PVC without storageClassName hangs Pending when the cluster has no default StorageClass.

func TestReconcileEtcd_PodTolerationOperatorIsCapitalized(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Etcd.Placement.Tolerations = []corev1.Toleration{{
		Key: "data.vkcs.cloud/nodegroup", Operator: "equal", Value: "standalone", Effect: corev1.TaintEffectNoSchedule,
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-etcd-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Tolerations) != 1 {
		t.Fatalf("tolerations=%d", len(pod.Spec.Tolerations))
	}
	if pod.Spec.Tolerations[0].Operator != corev1.TolerationOpEqual {
		t.Fatalf("operator=%q want Equal (K8s rejects lowercase)", pod.Spec.Tolerations[0].Operator)
	}
}

func TestReconcileEtcd_AppliesPodSecurityContextFromSpec(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	fsGroup := int64(2000)
	h.Plat.Etcd.PodSecurityContext = &corev1.PodSecurityContext{FSGroup: &fsGroup}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-etcd-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.SecurityContext == nil || pod.Spec.SecurityContext.FSGroup == nil || *pod.Spec.SecurityContext.FSGroup != 2000 {
		t.Fatalf("want Spec podSecurityContext.fsGroup applied, got %#v", pod.Spec.SecurityContext)
	}
}

func TestReconcileEtcd_DefaultPodSecurityContextFSGroup(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-etcd-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.SecurityContext == nil || pod.Spec.SecurityContext.FSGroup == nil || *pod.Spec.SecurityContext.FSGroup != DefaultEtcdFSGroup {
		t.Fatalf("want default fsGroup %d, got %#v", DefaultEtcdFSGroup, pod.Spec.SecurityContext)
	}
}

func TestReconcileStorage_PVCGetsStorageClassFromSpec(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.Size = "8Gi"
	h.Plat.Persistence.StorageClassName = "lvm-localpv"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "data-demo-storage-0-0", Namespace: "ns"}, &pvc); err != nil {
		t.Fatal(err)
	}
	if pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != "lvm-localpv" {
		t.Fatalf("storageClassName=%v want lvm-localpv", pvc.Spec.StorageClassName)
	}
	want := resource.MustParse("8Gi")
	if got := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; !got.Equal(want) {
		t.Fatalf("size=%s", got.String())
	}
}

func TestReconcileStorage_PVCStorageClassAliasField(t *testing.T) {
	t.Parallel()
	// SDK PlatformSpec has a single StorageClassName field (adapt maps chart aliases).
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.Size = "4Gi"
	h.Plat.Persistence.StorageClassName = "csi-ceph"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "data-demo-storage-0-0", Namespace: "ns"}, &pvc); err != nil {
		t.Fatal(err)
	}
	if pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != "csi-ceph" {
		t.Fatalf("storageClassName=%v want csi-ceph", pvc.Spec.StorageClassName)
	}
}

func TestReconcileStorage_WALPVCInheritsOrOverridesStorageClass(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.Size = "8Gi"
	h.Plat.Persistence.StorageClassName = "lvm-data"
	h.Plat.Persistence.WALEnabled = true
	h.Plat.Persistence.WALSize = "2Gi"
	h.Plat.Persistence.WALStorageClass = "lvm-wal"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var data, wal corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "data-demo-storage-0-0", Namespace: "ns"}, &data); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "wal-demo-storage-0-0", Namespace: "ns"}, &wal); err != nil {
		t.Fatal(err)
	}
	if data.Spec.StorageClassName == nil || *data.Spec.StorageClassName != "lvm-data" {
		t.Fatalf("data SC=%v", data.Spec.StorageClassName)
	}
	if wal.Spec.StorageClassName == nil || *wal.Spec.StorageClassName != "lvm-wal" {
		t.Fatalf("wal SC=%v", wal.Spec.StorageClassName)
	}
}

func TestReconcileStorage_PodTolerationNormalizedFromRole(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Storage.Placement.Tolerations = []corev1.Toleration{{
		Key: "ng", Operator: "EXISTS", Effect: corev1.TaintEffectNoSchedule,
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) == 0 {
		t.Fatal("no pods")
	}
	tol := pods.Items[0].Spec.Tolerations
	if len(tol) != 1 || tol[0].Operator != corev1.TolerationOpExists {
		t.Fatalf("want Exists, got %+v", tol)
	}
}
