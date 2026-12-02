package workload

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// Merged from reconcile_edges_test.go
func tlsAndTrustSecrets(h *cluster.Handle) []client.Object {
	return []client.Object{
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: TLSCertificateSecretName(h), Namespace: h.Namespace()},
			Data:       map[string][]byte{"tls.crt": []byte("c"), "tls.key": []byte("k")},
		},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: TrustBundleSecretName(h), Namespace: h.Namespace()},
			Data:       map[string][]byte{"ca-bundle.crt": []byte("ca")},
		},
	}
}

func TestApplyScheduling_TolerationsAndAffinity(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// storage 1x1 from testHandle
	h.Plat.Storage.Placement.Tolerations = []corev1.Toleration{{
		Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "tdb", Effect: corev1.TaintEffectNoSchedule,
	}}
	h.Plat.Storage.Placement.Affinity = &corev1.Affinity{
		NodeAffinity: &corev1.NodeAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
				NodeSelectorTerms: []corev1.NodeSelectorTerm{{
					MatchExpressions: []corev1.NodeSelectorRequirement{{
						Key: "zone", Operator: corev1.NodeSelectorOpIn, Values: []string{"a"},
					}},
				}},
			},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Tolerations) == 0 || pod.Spec.Affinity == nil {
		t.Fatalf("scheduling=%+v aff=%+v", pod.Spec.Tolerations, pod.Spec.Affinity)
	}
}

func TestReconcileEtcd_DeletesOrphanPods(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// etcd count already 1 from testHandle
	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-etcd-9", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleEtcd,
			},
			OwnerReferences: []metav1.OwnerReference{ownerRefs(h)[0]},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, orphan).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	err := c.Get(context.Background(), types.NamespacedName{Name: "demo-etcd-9", Namespace: "ns"}, &corev1.Pod{})
	if err == nil {
		t.Fatal("orphan etcd pod should be deleted")
	}
}

func TestEnsureSizedPVC_SkipsExisting(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal("second reconcile should skip existing PVC")
	}
}

func TestEnsureRouterPod_GetError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	boom := fmt.Errorf("get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Pod); ok {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err == nil {
		t.Fatal("expected get error")
	}
}

func TestReconcilePDBs_AlreadyExists(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	existing := &policyv1.PodDisruptionBudget{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-storage-pdb", Namespace: "ns"},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, existing).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcilePDBs(context.Background(), h); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileTCM_RoleScheduling(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.TCM.Placement.NodeSelector = map[string]string{"role": "tcm"}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.NodeSelector["role"] != "tcm" {
		t.Fatalf("tcm scheduling=%v", pod.Spec.NodeSelector)
	}
}

func TestListUnusablePVCs_AnnotatedOwned(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	trueVal := true
	owner := []metav1.OwnerReference{{
		APIVersion: "v1", Kind: "ConfigMap", Name: h.Name(), UID: h.Object.GetUID(), Controller: &trueVal,
	}}
	annotated := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-bad", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
			},
			Annotations:     map[string]string{meta.AnnotationPVCUnusable: "true"},
			OwnerReferences: owner,
		},
		Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimBound},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, annotated).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	list, err := r.ListUnusablePVCs(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0] != "data-bad" {
		t.Fatalf("list=%v", list)
	}
}

func TestReconcileAll_RouterErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	h.Plat.TCM.Enabled = false
	// etcd count already 1 from testHandle
	// storage 1x1 from testHandle
	boom := fmt.Errorf("router boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if p, ok := obj.(*corev1.Pod); ok && p.Labels[LabelRole] == RoleRouter {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "router") {
		t.Fatalf("err=%v", err)
	}
}

func TestReconcileAll_PDBErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	h.Plat.TCM.Enabled = false
	// etcd count already 1 from testHandle
	// storage 1x1 from testHandle
	boom := fmt.Errorf("pdb boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*policyv1.PodDisruptionBudget); ok {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "pdb") {
		t.Fatalf("err=%v", err)
	}
}

func TestResolveJobsImage_DefaultWithoutRegistry(t *testing.T) {
	t.Parallel()
	got := ResolveJobsImage(testHandle(), "")
	if got != "" {
		t.Fatalf("want empty without operator fallback, got=%q", got)
	}
}

func TestReconcileCredentials_SchemeError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).Build()
	r := &Reconciler{Client: c, Scheme: runtime.NewScheme()}
	if err := r.ReconcileCredentials(context.Background(), h); err == nil {
		t.Fatal("expected scheme error")
	}
}

func TestReconcileEtcd_NilTarantoolAndGetError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.StorageClassName = ""
	h.Plat.Etcd.PersistenceSC = ""
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err == nil || !strings.Contains(err.Error(), "storageClassName") {
		t.Fatalf("nil tarantool: want storageClassName error, got %v", err)
	}
	h = testHandle()
	boom := fmt.Errorf("get boom")
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Pod); ok {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileEtcd(context.Background(), h); err == nil {
		t.Fatal("expected etcd pod get error")
	}
}

func TestReconcileEtcd_SchemeErrorOnCreate(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// etcd count already 1 from testHandle
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: runtime.NewScheme()}
	if err := r.ReconcileEtcd(context.Background(), h); err == nil {
		t.Fatal("expected scheme error on pod create")
	}
}

func TestReconcileStorage_TLSGetErrorAndUnusablePVC(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.TLS.ExistingSecret = "missing-tls"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected TLS error during storage pod create")
	}

	h2 := testHandle(withNameNS("demo2", "ns"))
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h2.Object).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileStorage(context.Background(), h2); err != nil {
		t.Fatal(err)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c2.Get(context.Background(), types.NamespacedName{Name: "data-demo2-storage-0-0", Namespace: "ns"}, &pvc); err != nil {
		t.Fatal(err)
	}
	pvc.Status.Phase = corev1.ClaimLost
	if err := c2.Status().Update(context.Background(), &pvc); err != nil {
		t.Fatal(err)
	}
	if err := r2.ReconcileStorage(context.Background(), h2); err == nil {
		t.Fatal("expected unusable PVC error")
	}
}

func TestReconcileStorage_WithTLSAndTrust(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	objs := append([]client.Object{h.Object}, tlsAndTrustSecrets(h)...)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Volumes) < 3 {
		t.Fatalf("expected data+tls+trust volumes, got %+v", pod.Spec.Volumes)
	}
}

func TestReconcileStorage_PodGetError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Pod); ok {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected storage pod get error")
	}
}

func TestReconcileStorage_PVCGetError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.PersistentVolumeClaim); ok {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected PVC get error")
	}
}

func TestDeleteOrphansByRole_Paths(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// storage 1x1 from testHandle
	surplus := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-9-9", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleStorage,
			},
			OwnerReferences: []metav1.OwnerReference{ownerRefs(h)[0]},
		},
	}
	foreign := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-8-8", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleStorage,
			},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, surplus, foreign).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-9-9", Namespace: "ns"}, &corev1.Pod{}); err != nil {
		t.Fatal("surplus owned pod should remain without scale-down policy")
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-8-8", Namespace: "ns"}, &corev1.Pod{}); err != nil {
		t.Fatal("uncontrolled orphan should remain")
	}

	h.Plat.ScaleDownPolicy = meta.ScaleDownPolicyForce
	if err := c.Update(context.Background(), h.Object); err != nil {
		t.Fatal(err)
	}
	surplus2 := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-7-7", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleStorage,
			},
			OwnerReferences: []metav1.OwnerReference{ownerRefs(h)[0]},
		},
	}
	if err := c.Create(context.Background(), surplus2); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-7-7", Namespace: "ns"}, &corev1.Pod{}); err == nil {
		t.Fatal("surplus pod should be deleted with Force policy")
	}
}

func TestDeleteOrphansByRole_ListAndDeleteErrors(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// etcd count already 1 from testHandle
	listBoom := fmt.Errorf("list boom")
	c0 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if _, ok := list.(*corev1.PodList); ok {
					return listBoom
				}
				return cl.List(ctx, list, opts...)
			},
		}).Build()
	r0 := &Reconciler{Client: c0, Scheme: scheme}
	if err := r0.ReconcileEtcd(context.Background(), h); err == nil {
		t.Fatal("expected list error")
	}

	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-etcd-9", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleEtcd,
			},
			OwnerReferences: []metav1.OwnerReference{ownerRefs(h)[0]},
		},
	}
	delBoom := fmt.Errorf("delete boom")
	c1 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, orphan).
		WithInterceptorFuncs(interceptor.Funcs{
			Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				if p, ok := obj.(*corev1.Pod); ok && p.Name == "demo-etcd-9" {
					return delBoom
				}
				return cl.Delete(ctx, obj, opts...)
			},
		}).Build()
	r1 := &Reconciler{Client: c1, Scheme: scheme}
	if err := r1.ReconcileEtcd(context.Background(), h); err == nil {
		t.Fatal("expected delete error")
	}
}

func TestListUnusablePVCs_ListError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("list boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				return boom
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if _, err := r.ListUnusablePVCs(context.Background(), h); err == nil {
		t.Fatal("expected list error")
	}
}

func TestEnsureTCMPod_TLSAndErrors(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.TLS.ExistingSecret = "missing"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err == nil {
		t.Fatal("expected TLS error")
	}

	h2 := testHandle(withNameNS("tcm2", "ns"))
	objs := append(testObjects(h2), tlsAndTrustSecrets(h2)...)
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileClusterConfig(context.Background(), h2); err != nil {
		t.Fatal(err)
	}
	if err := r2.ReconcileTCM(context.Background(), h2); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c2.Get(context.Background(), types.NamespacedName{Name: "tcm2-tcm-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Volumes) < 2 {
		t.Fatalf("expected config+tls volumes, got %d", len(pod.Spec.Volumes))
	}

	boom := fmt.Errorf("get boom")
	c3 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Pod); ok {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r3 := &Reconciler{Client: c3, Scheme: scheme}
	if err := r3.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r3.ReconcileTCM(context.Background(), h); err == nil {
		t.Fatal("expected tcm pod get error")
	}

	r4 := &Reconciler{Client: c2, Scheme: runtime.NewScheme()}
	if err := r4.ReconcileTCM(context.Background(), h2); err == nil {
		t.Fatal("expected tcm pod scheme error")
	}
}

func TestEnsureRouterPod_TLSAndSchemeError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	objs := append([]client.Object{h.Object}, tlsAndTrustSecrets(h)...)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Volumes) < 2 {
		t.Fatalf("expected tls volumes on router, got %+v", pod.Spec.Volumes)
	}

	r2 := &Reconciler{Client: c, Scheme: runtime.NewScheme()}
	if err := r2.ReconcileRouter(context.Background(), h); err == nil {
		t.Fatal("expected router scheme error")
	}
}

func TestReconcileRouter_HeadlessServiceError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	boom := fmt.Errorf("service boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.Service); ok {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err == nil {
		t.Fatal("expected headless service error")
	}
}

func TestReconcilePDBs_RouterAndSchemeErrors(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	boom := fmt.Errorf("router pdb boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if pdb, ok := obj.(*policyv1.PodDisruptionBudget); ok && pdb.Name == "demo-router-pdb" {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcilePDBs(context.Background(), h); err == nil {
		t.Fatal("expected router pdb error")
	}

	r2 := &Reconciler{Client: c, Scheme: runtime.NewScheme()}
	if err := r2.ReconcilePDBs(context.Background(), h); err == nil {
		t.Fatal("expected pdb scheme error")
	}
}

func TestReconcileAll_TCMErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	h.Plat.TCM.Enabled = true
	// etcd count already 1 from testHandle
	// storage 1x1 from testHandle
	boom := fmt.Errorf("tcm boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if p, ok := obj.(*corev1.Pod); ok && strings.Contains(p.Name, "-tcm") {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "tcm") {
		t.Fatalf("err=%v", err)
	}
}

func TestApplyScheduling_RouterRoleSpecific(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	h.Plat.Router.Placement.NodeSelector = map[string]string{"role": "router-only"}
	h.Plat.Router.Placement.Tolerations = []corev1.Toleration{{
		Key: "router", Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule,
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.NodeSelector["role"] != "router-only" || len(pod.Spec.Tolerations) == 0 {
		t.Fatalf("router scheduling=%v tol=%v", pod.Spec.NodeSelector, pod.Spec.Tolerations)
	}
}

func TestEnsurePod_AppendTrustBundleError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	boom := fmt.Errorf("trust get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if key.Name == TrustBundleSecretName(h) {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err == nil {
		t.Fatal("expected trust bundle get error on router")
	}

	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if key.Name == TrustBundleSecretName(h) {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected trust bundle get error on storage")
	}

	if err := r2.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	r3 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r3.ReconcileTCM(context.Background(), h); err == nil {
		t.Fatal("expected trust bundle get error on tcm")
	}
}

func TestEnsureRouterPod_TLSMissingSecret(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	h.Plat.TLS.ExistingSecret = "router-tls"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err == nil {
		t.Fatal("expected router TLS error")
	}
}

func TestReconcileStorage_WALAndServiceErrors(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.WALEnabled = true
	h.Plat.Persistence.WALSize = "2Gi"
	boom := fmt.Errorf("wal pvc boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if pvc, ok := obj.(*corev1.PersistentVolumeClaim); ok && strings.HasPrefix(pvc.Name, "wal-") {
					return boom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected wal pvc error")
	}

	svcBoom := fmt.Errorf("service boom")
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testHandle(withNameNS("svc", "ns")).Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.Service); ok {
					return svcBoom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileStorage(context.Background(), testHandle(withNameNS("svc", "ns"))); err == nil {
		t.Fatal("expected storage service error")
	}
}

func TestEnsureStoragePod_NilLabelsPatchAndSchemeError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	key := types.NamespacedName{Namespace: "ns", Name: "demo-storage-0-0"}
	if err := c.Get(context.Background(), key, &pod); err != nil {
		t.Fatal(err)
	}
	pod.Labels = nil
	if err := c.Update(context.Background(), &pod); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), key, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Labels[LabelRole] != RoleStorage {
		t.Fatalf("labels=%v", pod.Labels)
	}

	r2 := &Reconciler{Client: c, Scheme: runtime.NewScheme()}
	if err := r2.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected storage pod scheme error")
	}
}

func TestReconcileEtcd_ExistingPodAndServiceError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// etcd count already 1 from testHandle
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal("second etcd reconcile should skip existing pods")
	}

	svcBoom := fmt.Errorf("etcd svc boom")
	h2 := testHandle(withNameNS("e2", "ns"))
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h2.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.Service); ok {
					return svcBoom
				}
				return cl.Create(ctx, obj, opts...)
			},
		}).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileEtcd(context.Background(), h2); err == nil {
		t.Fatal("expected etcd headless service error")
	}
}

func TestPodCreate_SchemeErrors(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	empty := runtime.NewScheme()
	owner := func(h *cluster.Handle) []metav1.OwnerReference {
		return ownerRefs(h)
	}

	t.Run("etcd", func(t *testing.T) {
		t.Parallel()
		h := testHandle(withNameNS("etcd-scheme", "ns"))
		// etcd count already 1 from testHandle
		pvc := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name: "data-etcd-scheme-etcd-0", Namespace: "ns",
				OwnerReferences: owner(h),
			},
		}
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, pvc).Build()
		r := &Reconciler{Client: c, Scheme: empty}
		if err := r.ReconcileEtcd(context.Background(), h); err == nil {
			t.Fatal("expected etcd pod scheme error")
		}
	})

	t.Run("router", func(t *testing.T) {
		t.Parallel()
		h := testHandle(withNameNS("router-scheme", "ns"))
		h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
		h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
		r := &Reconciler{Client: c, Scheme: empty}
		if err := r.ReconcileRouter(context.Background(), h); err == nil {
			t.Fatal("expected router pod scheme error")
		}
	})

	t.Run("storage", func(t *testing.T) {
		t.Parallel()
		h := testHandle(withNameNS("stor-scheme", "ns"))
		pvc := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name: "data-stor-scheme-storage-0-0", Namespace: "ns",
				OwnerReferences: owner(h),
			},
		}
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, pvc).Build()
		r := &Reconciler{Client: c, Scheme: empty}
		if err := r.ReconcileStorage(context.Background(), h); err == nil {
			t.Fatal("expected storage pod scheme error")
		}
	})

	t.Run("tcm", func(t *testing.T) {
		t.Parallel()
		h := testHandle(withNameNS("tcm-scheme", "ns"))
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).Build()
		r := &Reconciler{Client: c, Scheme: scheme}
		if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
			t.Fatal(err)
		}
		r.Scheme = empty
		if err := r.ReconcileTCM(context.Background(), h); err == nil {
			t.Fatal("expected tcm pod scheme error")
		}
	})
}

func lookupHandle() *cluster.Handle {
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns", UID: "uid-1"}}
	return &cluster.Handle{
		Object: obj,
		Plat: sdktypes.PlatformSpec{
			Images: sdktypes.ImagesSpec{App: "app:1"},
			Storage: sdktypes.RolePodSpec{Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")},
			}},
		},
		Labels: meta.DefaultLabelScheme(),
	}
}

func TestLookupAppPod_BudgetExhausted(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	h := lookupHandle()
	trueVal := true
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-0-0", Namespace: "ns",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "v1", Kind: "ConfigMap", Name: "demo", UID: "uid-1", Controller: &trueVal,
			}},
			Labels: meta.BaseLabels("demo", meta.RoleStorage),
		},
		Spec: corev1.PodSpec{
			Hostname:  "demo-storage-0-0",
			Subdomain: "demo-storage-0",
			Containers: []corev1.Container{{
				Name: "tarantool", Image: "app:1",
				Resources: corev1.ResourceRequirements{},
			}},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, pod).Build()
	r := &Reconciler{Client: c, Scheme: scheme, MaxPodDeletesPerReconcile: 1}
	r.podDeletes = 1
	r.WorkloadsIncomplete = true
	got, err := r.lookupAppPod(context.Background(), h, pod.Name, pod.Name, "demo-storage-0", pod, "")
	if err != nil || got == nil || got.Name != pod.Name {
		t.Fatalf("budget keeps pod: %v err=%v", got, err)
	}
}

func TestListRolePods(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	h := lookupHandle()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-0-0", Namespace: "ns",
			Labels: meta.BaseLabels("demo", meta.RoleStorage),
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, pod).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	m, err := r.listRolePods(context.Background(), h, "demo", RoleStorage)
	if err != nil || m[pod.Name] == nil {
		t.Fatalf("list: %v err=%v", m, err)
	}
}

func TestReconcileEtcd_CreatesPodsPVCService(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Etcd.Placement.NodeSelector = map[string]string{"disk": "ssd"}
	h.Plat.Etcd.PersistenceSC = "lvm-localpv"
	h.Plat.Etcd.PersistenceSize = "2Gi"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}

	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) != 1 {
		t.Fatalf("etcd pods=%d want 1", len(pods.Items))
	}
	if pods.Items[0].Spec.NodeSelector["disk"] != "ssd" {
		t.Fatalf("scheduling not applied: %+v", pods.Items[0].Spec.NodeSelector)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Name: "data-demo-etcd-0", Namespace: "ns"}, &pvc); err != nil {
		t.Fatal(err)
	}
	if pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != "lvm-localpv" {
		t.Fatalf("storageClass=%v", pvc.Spec.StorageClassName)
	}
	want := resource.MustParse("2Gi")
	if got := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; !got.Equal(want) {
		t.Fatalf("size=%s want 2Gi", got.String())
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-etcd-headless", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.ClusterIP != corev1.ClusterIPNone {
		t.Fatalf("ClusterIP=%s", svc.Spec.ClusterIP)
	}
}

func TestReconcileRouter_CreatesAndDisables(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	h.Plat.Router.Placement.NodeSelector = map[string]string{"role": "router"}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}

	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.NodeSelector["role"] != "router" {
		t.Fatalf("router scheduling=%v", pod.Spec.NodeSelector)
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}

	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"), client.MatchingLabels{LabelRole: RoleRouter})
	if len(pods.Items) != 0 {
		t.Fatalf("disabled router should delete orphans: %d", len(pods.Items))
	}
}

func TestReconcileTCM_ServiceToggle(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// default tcmEnabled → Service created
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-tcm", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}

	// disabled service → no TCM pods (and no Service)
	h2 := testHandle(withNameNS("off", "ns"))
	h2.Plat.TCM.Enabled = false
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h2)...).Build()
	r2 := &Reconciler{Client: c2, Scheme: scheme}
	if err := r2.ReconcileClusterConfig(context.Background(), h2); err != nil {
		t.Fatal(err)
	}
	if err := r2.ReconcileTCM(context.Background(), h2); err != nil {
		t.Fatal(err)
	}
	var svcList corev1.ServiceList
	_ = c2.List(context.Background(), &svcList, client.InNamespace("ns"), client.MatchingLabels{LabelRole: RoleTCM})
	if len(svcList.Items) != 0 {
		t.Fatalf("tcm service should be omitted when disabled: %d", len(svcList.Items))
	}
	var podList corev1.PodList
	_ = c2.List(context.Background(), &podList, client.InNamespace("ns"), client.MatchingLabels{LabelRole: RoleTCM})
	if len(podList.Items) != 0 {
		t.Fatalf("tcm pods should be omitted when service disabled: %d", len(podList.Items))
	}
}

func TestReconcileTCM_ReplicaCountAndResources(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.TCM.ReplicaCount = 3
	h.Plat.TCM.Resources = corev1.ResourceRequirements{
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("50m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("25m"),
			corev1.ResourceMemory: resource.MustParse("128Mi"),
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(testObjects(h)...).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"), client.MatchingLabels{LabelRole: RoleTCM})
	if len(pods.Items) != 3 {
		t.Fatalf("tcm pods=%d want 3", len(pods.Items))
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-tcm-1", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.Containers[0].Resources.Requests.Cpu().String() != "25m" {
		t.Fatalf("cpu request=%s", pod.Spec.Containers[0].Resources.Requests.Cpu())
	}

	h.Plat.TCM.ReplicaCount = 1
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"), client.MatchingLabels{LabelRole: RoleTCM})
	if len(pods.Items) != 1 {
		t.Fatalf("after scale-down pods=%d want 1", len(pods.Items))
	}

	h.Plat.TCM.Resources.Limits[corev1.ResourceCPU] = resource.MustParse("100m")
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.Containers[0].Resources.Limits.Cpu().String() != "100m" {
		t.Fatalf("cpu limit after recreate=%s", pod.Spec.Containers[0].Resources.Limits.Cpu())
	}
}

func TestReconcilePDBs_CreatesStorageAndRouter(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Topology.RouterShards, h.Plat.Topology.RouterReplicas = 1, 1
	h.Plat.Topology.RouterEnabled, h.Plat.RouterEnabled = true, true
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}

	if err := r.ReconcilePDBs(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var storagePDB, routerPDB policyv1.PodDisruptionBudget
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-pdb", Namespace: "ns"}, &storagePDB); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-pdb", Namespace: "ns"}, &routerPDB); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileAll_CreatesWorkloads(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	h.Plat.Topology.EtcdCount = 1
	h.Plat.TCM.Enabled = false
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileAll(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"))
	// storage 1 + etcd 1 (router + tcm disabled)
	if len(pods.Items) < 2 {
		t.Fatalf("pods=%d want >=2", len(pods.Items))
	}
	var sec corev1.Secret
	if err := c.Get(context.Background(), types.NamespacedName{Name: CredentialsSecretName(h), Namespace: "ns"}, &sec); err != nil {
		t.Fatal(err)
	}
}

func TestAllowStorageScaleDown(t *testing.T) {
	t.Parallel()
	h := testHandle()
	h.Plat.ScaleDownPolicy = ""
	if AllowStorageScaleDown(h) {
		t.Fatal("default forbid")
	}
	h.Plat.ScaleDownPolicy = meta.ScaleDownPolicyForce
	if !AllowStorageScaleDown(h) {
		t.Fatal("Force should allow")
	}
	h2 := testHandle()
	h2.Object.SetAnnotations(map[string]string{meta.AnnotationAllowScaleDown: "true"})
	if !AllowStorageScaleDown(h2) {
		t.Fatal("annotation should allow")
	}
}

func TestListUnusablePVCs_LostAndOwned(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)

	h := testHandle()
	trueVal := true
	owner := []metav1.OwnerReference{{
		APIVersion: "v1", Kind: "ConfigMap", Name: h.Name(), UID: h.Object.GetUID(), Controller: &trueVal,
	}}
	lost := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-lost", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
			},
			OwnerReferences: owner,
		},
		Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimLost},
	}
	ok := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-ok", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
			},
			OwnerReferences: owner,
		},
		Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimBound},
	}
	foreign := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-foreign", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
			},
			Annotations: map[string]string{meta.AnnotationPVCUnusable: "true"},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, lost, ok, foreign).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	list, err := r.ListUnusablePVCs(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0] != "data-lost" {
		t.Fatalf("list=%v", list)
	}
}

func TestSchedulingFallbackToGlobal(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Placement.NodeSelector = map[string]string{"pool": "db"}
	// storage 1x1 from testHandle
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.NodeSelector["pool"] != "db" {
		t.Fatalf("global scheduling fallback failed: %v", pod.Spec.NodeSelector)
	}
}

func TestListSurplusStoragePods(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-9-9", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleStorage,
			},
			OwnerReferences: []metav1.OwnerReference{ownerRefs(h)[0]},
		},
	}
	if err := c.Create(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	surplus, err := r.ListSurplusStoragePods(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if len(surplus) != 1 || surplus[0] != "demo-storage-9-9" {
		t.Fatalf("surplus=%v", surplus)
	}
	ok, err := r.HasSurplusStoragePods(context.Background(), h)
	if err != nil || !ok {
		t.Fatalf("HasSurplus=%v err=%v", ok, err)
	}
}
