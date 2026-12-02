package workload

import (
	"context"
	"testing"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/tt"
	"tarantool-operator/pkg/sdk/workload/meta"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileStorageCreatesPodsPVCsServices(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(2, 2))
	h.Plat.Images.App = "reg/tdb:3.2.0"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) != 4 {
		t.Fatalf("pods=%d want 4", len(pods.Items))
	}

	var pvcs corev1.PersistentVolumeClaimList
	if err := c.List(context.Background(), &pvcs, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(pvcs.Items) != 4 {
		t.Fatalf("pvcs=%d want 4", len(pvcs.Items))
	}

	var svcs corev1.ServiceList
	if err := c.List(context.Background(), &svcs, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(svcs.Items) != 2 {
		t.Fatalf("services=%d want 2 (one per shard)", len(svcs.Items))
	}

	if pods.Items[0].Spec.Containers[0].Image != "reg/tdb:3.2.0" {
		t.Fatalf("image=%s", pods.Items[0].Spec.Containers[0].Image)
	}
}

func TestReconcileStorage_ElectionPreStop(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(1, 1))
	h.Plat.Images.App = "reg/tdb:3.2.0"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	want := tt.ShellInlineCommand(tt.ElectionPreStopScript())
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Labels[meta.LabelRole] != RoleStorage {
			continue
		}
		c := p.Spec.Containers[0]
		if c.Lifecycle == nil || c.Lifecycle.PreStop == nil {
			t.Fatalf("%s: missing preStop", p.Name)
		}
		got := c.Lifecycle.PreStop.Exec.Command
		if len(got) != len(want) {
			t.Fatalf("%s: preStop command len got=%v want=%v", p.Name, got, want)
		}
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("%s: preStop[%d] got=%q want=%q", p.Name, j, got[j], want[j])
			}
		}
		return
	}
	t.Fatal("no storage pod")
}

func TestReconcileStorageDeletesOrphans(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(1, 1))
	h.Plat.ScaleDownPolicy = meta.ScaleDownPolicyForce
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}

	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "demo-storage-9-9",
			Namespace:       "ns",
			Labels:          testBaseLabels("demo", RoleStorage),
			OwnerReferences: ownerRefs(h),
		},
	}
	if err := c.Create(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"))
	if len(pods.Items) != 1 {
		t.Fatalf("after orphan cleanup pods=%d want 1", len(pods.Items))
	}
}

func TestReconcileStorage_ForbidKeepsOrphan(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(1, 1))
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "demo-storage-9-9",
			Namespace:       "ns",
			Labels:          testBaseLabels("demo", RoleStorage),
			OwnerReferences: ownerRefs(h),
		},
	}
	if err := c.Create(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	_ = c.List(context.Background(), &pods, client.InNamespace("ns"))
	if len(pods.Items) != 2 {
		t.Fatalf("Forbid should keep orphan: pods=%d", len(pods.Items))
	}
}

func TestReconcileStorage_ShardTemplateLabels(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(2, 1))
	h.Plat.Storage.ShardTemplateLabels = map[string]map[string]string{
		"0": {"shard-tier": "hot", "": "skip"},
		"1": {"shard-tier": "cold"},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods); err != nil {
		t.Fatal(err)
	}
	for _, p := range pods.Items {
		switch p.Labels[LabelShard] {
		case "0":
			if p.Labels["shard-tier"] != "hot" {
				t.Fatalf("shard 0 labels=%v", p.Labels)
			}
		case "1":
			if p.Labels["shard-tier"] != "cold" {
				t.Fatalf("shard 1 labels=%v", p.Labels)
			}
		}
	}
}

func TestReconcileStorage_HeadlessDisabled(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withShardsRF(1, 1))
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-storage-0"}, &corev1.Service{}); err != nil {
		t.Fatal("headless service should exist when enabled")
	}
	h.Plat.ManagedServices.StorageHeadless.Enabled = false
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-storage-0"}, &corev1.Service{}); err == nil {
		t.Fatal("headless service should be deleted when disabled")
	}
}

func TestReconcileTCM_RecreateWhenTLSAdded(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.TLS.Enabled = true
	objs := append(testObjects(h), tlsAndTrustSecrets(h)...)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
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
	hasTLS := false
	for _, v := range pod.Spec.Volumes {
		if v.Name == "tdb-tls" {
			hasTLS = true
		}
	}
	if !hasTLS {
		t.Fatal("expected tls volume on tcm pod")
	}

	pod.Spec.Volumes = []corev1.Volume{{Name: "tcm-config"}}
	if err := c.Update(context.Background(), &pod); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(context.Background(), h); err != nil {
		t.Fatal(err)
	}
}

type testHooks struct {
	bootstrap bool
}

func (h testHooks) RolesCfg() map[string]any              { return config.MetricsExportRolesCfg() }
func (h testHooks) ExtraUsers() []sdktypes.CredentialUser { return nil }
func (h testHooks) ShardingRoles(group string) []string {
	switch group {
	case sdktypes.GroupRouters:
		return []string{"router"}
	case sdktypes.GroupStorages:
		return []string{"storage"}
	default:
		return nil
	}
}
func (h testHooks) BootstrapEnabled() bool              { return h.bootstrap }
func (testHooks) ProductConfigDefaults() map[string]any { return nil }
func (h testHooks) ConfigFingerprintExtra() string      { return "test" }

// testOwner is a Kind-free owner object (ConfigMap) with instance labels.
func testOwner(name, ns string) client.Object {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:       name,
			Namespace:  ns,
			UID:        types.UID("uid-1"),
			Generation: 3,
			Labels:     map[string]string{meta.InstanceKey: name},
		},
	}
}

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	_ = batchv1.AddToScheme(s)
	_ = policyv1.AddToScheme(s)
	return s
}

type handleOpt func(*cluster.Handle)

func withNameNS(name, ns string) handleOpt {
	return func(h *cluster.Handle) {
		h.Object = testOwner(name, ns)
	}
}

func withShardsRF(shards, rf int) handleOpt {
	return func(h *cluster.Handle) {
		h.Plat.Topology.StorageShards = shards
		h.Plat.Topology.StorageReplicas = rf
	}
}

func withRouter(shards, rf int, enabled bool) handleOpt {
	return func(h *cluster.Handle) {
		h.Plat.Topology.RouterEnabled = enabled
		h.Plat.RouterEnabled = enabled
		h.Plat.Topology.RouterShards = shards
		h.Plat.Topology.RouterReplicas = rf
	}
}

// testHandle builds a Kind-free Handle matching historical baseCluster defaults
// (storage 1×1, etcd 1, router on 1×1, TCM on, persistence standard/8Gi).
func testHandle(opts ...handleOpt) *cluster.Handle {
	obj := testOwner("demo", "ns")
	h := &cluster.Handle{
		Object: obj,
		Plat: sdktypes.PlatformSpec{
			Topology: sdktypes.TopologySpec{
				StorageShards:   1,
				StorageReplicas: 1,
				RouterEnabled:   true,
				RouterShards:    1,
				RouterReplicas:  1,
				EtcdCount:       1,
			},
			RouterEnabled: true,
			Persistence: sdktypes.PersistenceSpec{
				Size:             "8Gi",
				StorageClassName: "standard",
			},
			Etcd: sdktypes.EtcdRuntime{
				Prefix:          config.DefaultEtcdPrefix,
				PersistenceSize: "1Gi",
				PersistenceSC:   "standard",
			},
			TCM:         sdktypes.TCMSpec{Enabled: true, ReplicaCount: 1},
			TrustBundle: sdktypes.TrustBundleSpec{AutoReload: true},
			Credentials: sdktypes.CredentialsRuntime{
				ClientUser:       "client",
				ClientSecretName: "platform-client",
				ClientSecretKey:  "password",
			},
			ManagedServices: sdktypes.ManagedServicesSpec{
				RouterHeadless:  sdktypes.ManagedServiceSpec{Enabled: true},
				StorageHeadless: sdktypes.ManagedServiceSpec{Enabled: true},
			},
		},
		Config: sdktypes.ConfigDesire{
			BootstrapEnabled:  true,
			BootstrapStrategy: "auto",
			Failover:          sdktypes.FailoverElection,
		},
		Hooks:   testHooks{bootstrap: true},
		Labels:  meta.DefaultLabelScheme(),
		Mutator: sdktypes.NopMutator{},
	}
	for _, o := range opts {
		o(h)
	}
	return h
}

// withClientSecret returns a Secret matching h.Plat.Credentials client password ref.
func withClientSecret(h *cluster.Handle) *corev1.Secret {
	name := h.Plat.Credentials.ClientSecretName
	if name == "" {
		name = "platform-client"
	}
	key := h.Plat.Credentials.ClientSecretKey
	if key == "" {
		key = "password"
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: h.Namespace()},
		Data:       map[string][]byte{key: []byte("test-pass")},
	}
}

// testObjects returns the cluster owner plus platform credential Secret for fake clients.
func testObjects(h *cluster.Handle, extra ...client.Object) []client.Object {
	out := []client.Object{h.Object, withClientSecret(h)}
	return append(out, extra...)
}

func ownerRefs(h *cluster.Handle) []metav1.OwnerReference {
	trueVal := true
	return []metav1.OwnerReference{{
		APIVersion: "v1",
		Kind:       "ConfigMap",
		Name:       h.Name(),
		UID:        h.Object.GetUID(),
		Controller: &trueVal,
	}}
}

func testBaseLabels(instance, role string) map[string]string {
	return meta.BaseLabels(instance, role)
}

func TestEnsureSizedPVC_RejectsLost(t *testing.T) {
	scheme := testScheme(t)
	h := testHandle()
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-x", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey:  meta.AppNameVal,
				meta.InstanceKey: "demo",
			},
			OwnerReferences: ownerRefs(h),
			Annotations:     map[string]string{meta.AnnotationPVCUnusable: "true"},
		},
		Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimLost},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, pvc).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	list, err := r.ListUnusablePVCs(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 unusable, got %v", list)
	}
}

func TestPVCUnusableMessage(t *testing.T) {
	if meta.AnnotationPVCUnusable == "" || len(meta.AnnotationPVCUnusable) < 5 {
		t.Fatal("unexpected annotation")
	}
}
