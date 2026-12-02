package workload

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// Merged from helpers_cover_test.go
func fakeClient(t *testing.T) client.Client {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	return fake.NewClientBuilder().WithScheme(s).Build()
}

func TestSpecAndResources_NilGuards(t *testing.T) {
	t.Parallel()
	if storageVolumeSize(nil) != DefaultDataSize || storageStorageClass(nil) != "" {
		t.Fatal("storage nil")
	}
	if etcdVolumeSize(nil) != DefaultEtcdSize || etcdStorageClass(nil) != "" {
		t.Fatal("etcd nil")
	}
	if storageResources(nil).Requests != nil || routerResources(nil).Requests != nil || etcdResources(nil).Requests != nil {
		t.Fatal("nil resource reqs")
	}
	if !tcmEnabled(nil) {
		t.Fatal("tcm nil defaults true")
	}
	h := &cluster.Handle{
		Object: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}},
		Plat: sdktypes.PlatformSpec{
			Storage: sdktypes.RolePodSpec{Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1")},
			}},
			Router: sdktypes.RolePodSpec{Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2")},
			}},
			Etcd: sdktypes.EtcdRuntime{Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("3")},
			}},
			TCM: sdktypes.TCMSpec{Enabled: true},
		},
	}
	if q := storageResources(h).Requests[corev1.ResourceCPU]; q.Cmp(resource.MustParse("1")) != 0 {
		t.Fatal("stor", q.String())
	}
	if q := routerResources(h).Requests[corev1.ResourceCPU]; q.Cmp(resource.MustParse("2")) != 0 {
		t.Fatal("router", q.String())
	}
	if q := etcdResources(h).Requests[corev1.ResourceCPU]; q.Cmp(resource.MustParse("3")) != 0 {
		t.Fatal("etcd", q.String())
	}
	if !tcmEnabled(h) {
		t.Fatal("tcm on")
	}
}

func TestAnnotationsSubsetMatch(t *testing.T) {
	t.Parallel()
	if !annotationsSubsetMatch(map[string]string{"a": "1", "b": "2"}, map[string]string{"a": "1"}) {
		t.Fatal("subset")
	}
	if annotationsSubsetMatch(map[string]string{"a": "1"}, map[string]string{"a": "1", "b": "2"}) {
		t.Fatal("not subset")
	}
}

func TestApplyTrustBundleAndWorkloadsFP(t *testing.T) {
	t.Parallel()
	pod := &corev1.Pod{}
	applyTrustBundleAnnotation(nil, "x")
	applyTrustBundleAnnotation(pod, "fp1")
	if pod.Annotations[AnnotationTrustBundle] != "fp1" {
		t.Fatal("trust ann")
	}
	applyInstanceWorkloadsFP(nil, "fp")
	applyInstanceWorkloadsFP(pod, "")
	applyInstanceWorkloadsFP(pod, "wf1")
	if pod.Annotations[AnnotationInstanceWorkloadsFP] != "wf1" {
		t.Fatal("wf fp")
	}
}

func TestContainerResourcesNeedRecreate(t *testing.T) {
	t.Parallel()
	want := corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1")}}
	pod := &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "tarantool", Resources: want}}}}
	if containerResourcesNeedRecreate(pod, "tarantool", want) {
		t.Fatal("match")
	}
	if !containerResourcesNeedRecreate(pod, "missing", want) {
		t.Fatal("missing container")
	}
	if containerResourcesNeedRecreate(nil, "tarantool", want) {
		t.Fatal("nil pod")
	}
}

func TestApplyPVCRetention_IncompleteLabels(t *testing.T) {
	t.Parallel()
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	if err := ApplyPVCRetentionOnDelete(context.Background(), fakeClient(t), obj, PVCRetentionRetain, RetentionLabels{}); err == nil {
		t.Fatal("labels required")
	}
}

func coverHandleOpts(h *cluster.Handle) {
	h.Plat.Images = sdktypes.ImagesSpec{App: "app:1", Etcd: "etcd:1"}
	h.Plat.Persistence.WALEnabled = true
	h.Plat.Persistence.WALSize = "2Gi"
	h.Plat.Persistence.WALStorageClass = "wal-sc"
	h.Plat.Persistence.Size = "8Gi"
	h.Plat.Persistence.StorageClassName = "sc"
	h.Plat.Etcd.PersistenceSize = "1Gi"
	h.Plat.Etcd.PersistenceSC = "etcd-sc"
	h.Plat.TCM = sdktypes.TCMSpec{Enabled: true, ReplicaCount: 2, Resources: corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m")},
	}}
	h.Plat.Storage = sdktypes.RolePodSpec{Resources: corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
	}, TemplateAnnotations: map[string]string{"stor-ann": "1"}}
	h.Plat.Router = sdktypes.RolePodSpec{Resources: corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m")},
	}}
	h.Plat.TLS = sdktypes.TLSSpec{Enabled: false}
	h.Plat.Credentials.ClientSecretName = "custom-pwd"
	h.Plat.Credentials.ClientSecretKey = "password"
}

func TestWorkloadsFingerprint_FullDigest(t *testing.T) {
	t.Parallel()
	h := testHandle(coverHandleOpts)
	fp := WorkloadsFingerprint(h, "im:default")
	if fp == "" || !containsAll(fp, "img=", "etcdImg=", "wal=", "data=", "walVol=", "etcdVol=", "tcm=", "storRes=", "rtrRes=", "tls=", "pwd=custom-pwd", "im=im:default") {
		t.Fatalf("fp=%q", fp)
	}
	h.Object.SetAnnotations(map[string]string{AnnotationWorkloadsApplied: fp})
	if !WorkloadsUnchanged(h, "im:default") || WorkloadsApplied(h) != fp {
		t.Fatal("applied fp")
	}
	if WorkloadsApplied(nil) != "" {
		t.Fatal("nil handle applied")
	}
	emptyObj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "ns"}}
	if WorkloadsApplied(&cluster.Handle{Object: emptyObj}) != "" {
		t.Fatal("no annotations")
	}
	h.Plat.Credentials.ClientSecretName = ""
	if fp := WorkloadsFingerprint(h, ""); !contains(fp, "pwd=demo-tdb-credentials") {
		t.Fatalf("default pwd secret: %q", fp)
	}
}

func TestAppPodRecreateReason_AllBranches(t *testing.T) {
	t.Parallel()
	h := testHandle(coverHandleOpts)
	h.Plat.TrustBundle.AutoReload = true
	wantTrust := "demo-ca:abc"
	wantRes := storageResources(h)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-storage-0-0", Annotations: map[string]string{
			AnnotationTrustBundle: wantTrust,
		}},
		Spec: corev1.PodSpec{
			SecurityContext: appPodSecurityContext(h),
			Hostname:        "demo-storage-0-0",
			Subdomain:       "demo-storage-0",
			Containers: []corev1.Container{{
				Name: "tarantool", Resources: wantRes,
				Env: EtcdConfigEnv(h),
			}},
		},
	}
	if r := appPodRecreateReason(pod, h, wantTrust, pod.Spec.Hostname, pod.Spec.Subdomain, wantRes, ""); r != "central-config" {
		t.Fatalf("central-config: %q", r)
	}
	pod.Spec.Containers[0].Env = append(pod.Spec.Containers[0].Env, CredentialEnv(h)...)
	pod.Annotations[AnnotationTrustBundle] = "stale"
	if r := appPodRecreateReason(pod, h, wantTrust, pod.Spec.Hostname, pod.Spec.Subdomain, wantRes, ""); r != recreateReasonTrustBundle {
		t.Fatalf("trust: %q", r)
	}
	pod.Annotations[AnnotationTrustBundle] = wantTrust
	pod.Spec.SecurityContext = nil
	if r := appPodRecreateReason(pod, h, wantTrust, pod.Spec.Hostname, pod.Spec.Subdomain, wantRes, ""); r != "podSecurityContext" {
		t.Fatalf("podSecurityContext: %q", r)
	}
	pod.Spec.SecurityContext = appPodSecurityContext(h)
	pod.Spec.Containers[0].Resources = corev1.ResourceRequirements{}
	if r := appPodRecreateReason(pod, h, wantTrust, pod.Spec.Hostname, pod.Spec.Subdomain, wantRes, ""); r != "resources" {
		t.Fatalf("resources: %q", r)
	}
	pod.Spec.Containers[0].Resources = wantRes
	pod.Spec.Subdomain = "wrong"
	if r := appPodRecreateReason(pod, h, wantTrust, pod.Spec.Hostname, "demo-storage-0", wantRes, ""); r != "dns" {
		t.Fatalf("dns: %q", r)
	}
}

func TestTCMHelpers_NilAndRecreate(t *testing.T) {
	t.Parallel()
	if tcmResources(nil).Requests != nil {
		t.Fatal("nil tcm resources")
	}
	h := testHandle(coverHandleOpts)
	h.Plat.TLS.Enabled = false
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "tcm"}}},
	}
	if !tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("missing cfg hash")
	}
	pod.Annotations[AnnotationTCMConfigHash] = "cfg"
	pod.Annotations[AnnotationTrustBundle] = "trust"
	pod.Spec.Volumes = []corev1.Volume{{
		Name: "tcm-config",
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{SecretName: TCMConfigSecretName(h)},
		},
	}}
	pod.Spec.Containers[0].Resources = tcmResources(h)
	if tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("should match")
	}
	if !podHasVolume(pod, "tcm-config") || !podHasSecretVolume(pod, "tcm-config", TCMConfigSecretName(h)) {
		t.Fatal("volume helpers")
	}
	h.Plat.TLS.Enabled = true
	if !tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("tls enabled without tls volume should recreate")
	}
	pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: tlsVolumeName})
	if tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("should match with tls volume")
	}
	pod.Spec.Volumes[0].Secret.SecretName = "wrong-secret"
	if !tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("wrong secret name")
	}
	pod.Spec.Volumes[0].Secret.SecretName = TCMConfigSecretName(h)
	pod.Spec.Containers[0].Resources = corev1.ResourceRequirements{}
	if !tcmPodNeedsRecreate(pod, h, "cfg", "trust") {
		t.Fatal("resource drift")
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexSub(s, sub))
}

func indexSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestResolveImage(t *testing.T) {
	t.Parallel()
	if got := ResolveImage(testHandle()); got == "" {
		t.Fatal("default image empty")
	}
	h := testHandle()
	h.Plat.Images.App = "registry.example/tdb:1.0"
	if got := ResolveImage(h); got != "registry.example/tdb:1.0" {
		t.Fatalf("got=%s", got)
	}
	h.Plat.Images.App = "quay.io/org/tdb:1.0"
	if got := ResolveImage(h); got != "quay.io/org/tdb:1.0" {
		t.Fatalf("full repo got=%s", got)
	}
}

func TestResolveJobsImagePaths(t *testing.T) {
	t.Parallel()
	h := testHandle()
	if got := ResolveJobsImage(h, "fallback:1"); got != "fallback:1" {
		t.Fatalf("fallback=%s", got)
	}
	h.Plat.Images.Jobs = "spec-jobs:2"
	if got := ResolveJobsImage(h, "fallback:1"); got != "spec-jobs:2" {
		t.Fatalf("spec=%s", got)
	}
	h.Object.SetAnnotations(map[string]string{config.AnnotationJobsImage: "ann-jobs:3"})
	if got := ResolveJobsImage(h, "fallback:1"); got != "ann-jobs:3" {
		t.Fatalf("ann=%s", got)
	}
	h2 := testHandle()
	if got := ResolveJobsImage(h2, ""); got != "" {
		t.Fatalf("empty fallback must stay empty (no hardcoded default), got=%q", got)
	}
}

func TestReconcileStorage_WALCreatesWalPVC(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.WALEnabled = true
	h.Plat.Persistence.WALSize = "2Gi"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "wal-demo-storage-0-0"}, &pvc); err != nil {
		t.Fatalf("wal pvc: %v", err)
	}
	if pvc.Spec.Resources.Requests.Storage().String() != "2Gi" {
		t.Fatalf("wal size=%s", pvc.Spec.Resources.Requests.Storage().String())
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-storage-0-0"}, &pod); err != nil {
		t.Fatal(err)
	}
	foundWal := false
	for _, v := range pod.Spec.Volumes {
		if v.Name == "wal" || (v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName == "wal-demo-storage-0-0") {
			foundWal = true
		}
	}
	if !foundWal {
		t.Fatalf("expected wal volume on pod: %+v", pod.Spec.Volumes)
	}
}

func TestReconcileEtcd_CustomImage(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Images.Etcd = "reg.io/etcd:3.5"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-etcd-0"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.Containers[0].Image != "reg.io/etcd:3.5" {
		t.Fatalf("image=%s", pod.Spec.Containers[0].Image)
	}
}

func TestReconcileEtcd_ImageFromGlobalRegistry(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Images.Etcd = "global.reg/bitnami/etcd:v1"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-etcd-0"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.Containers[0].Image != "global.reg/bitnami/etcd:v1" {
		t.Fatalf("image=%s", pod.Spec.Containers[0].Image)
	}
}

func TestReconcileEtcd_EmptyRepositoryFallsBack(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Images.Etcd = ""
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "demo-etcd-0"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Spec.Containers[0].Image != DefaultEtcdImage {
		t.Fatalf("image=%s want %s", pod.Spec.Containers[0].Image, DefaultEtcdImage)
	}
}

func TestHasSurplusStoragePods_False(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	ok, err := r.HasSurplusStoragePods(context.Background(), h)
	if err != nil || ok {
		t.Fatalf("HasSurplus=%v err=%v", ok, err)
	}
	// Unowned surplus pod must be ignored.
	orphan := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-9-9", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				LabelRole: RoleStorage,
			},
		},
	}
	if err := c.Create(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	surplus, err := r.ListSurplusStoragePods(context.Background(), h)
	if err != nil || len(surplus) != 0 {
		t.Fatalf("unowned surplus=%v err=%v", surplus, err)
	}
}

func TestReconcileStorage_WALFallsBackToDataSize(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.WALEnabled = true
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pvc corev1.PersistentVolumeClaim
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "wal-demo-storage-0-0"}, &pvc); err != nil {
		t.Fatal(err)
	}
	if pvc.Spec.Resources.Requests.Storage().String() != "8Gi" {
		t.Fatalf("wal fallback size=%s", pvc.Spec.Resources.Requests.Storage().String())
	}
}

func TestReconcileEtcd_RepoOnlyImageAndDefaultCount(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// default count (no ReplicaCount) + image; keep Persistence from helper then clear count
	h.Plat.Topology.EtcdCount = 3
	h.Plat.Images.Etcd = "bitnami/etcd:3.5.15"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileEtcd(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns")); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) != 3 {
		t.Fatalf("default etcd count pods=%d", len(pods.Items))
	}
	if pods.Items[0].Spec.Containers[0].Image != "bitnami/etcd:3.5.15" {
		t.Fatalf("image=%s", pods.Items[0].Spec.Containers[0].Image)
	}
}

func TestReconcileStorage_PatchesExistingLabels(t *testing.T) {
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
	pod.Labels[meta.LabelVShardRole] = "wrong"
	if err := c.Update(context.Background(), &pod); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), key, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Labels[meta.LabelVShardRole] != meta.VShardRolePrimary {
		t.Fatalf("labels=%v", pod.Labels)
	}
}

func TestReconcileAll_CredentialsErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	// Missing passwordSecretRef Secret → credentials fail.
	h.Plat.Credentials.ClientSecretName = "missing"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatalf("err=%v", err)
	}
}

func TestResolveClientPassword_DefaultKeyAndMissing(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Credentials.ClientSecretName = "pw"
	h.Plat.Credentials.ClientSecretKey = ""
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "pw", Namespace: "ns"},
		Data:       map[string][]byte{"password": []byte("x")},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, sec).Build()
	got, err := ResolveClientPassword(context.Background(), c, h)
	if err != nil || got != "x" {
		t.Fatalf("got=%q err=%v", got, err)
	}
	sec.Data = map[string][]byte{"other": []byte("y")}
	if err := c.Update(context.Background(), sec); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveClientPassword(context.Background(), c, h); err == nil {
		t.Fatal("expected missing key error")
	}
}

func TestListSurplusStoragePods_ListError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("list boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				return boom
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if _, err := r.ListSurplusStoragePods(context.Background(), h); err == nil {
		t.Fatal("expected list error")
	}
}

func TestReconcileAll_EtcdErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	boom := fmt.Errorf("etcd boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.PersistentVolumeClaim); ok {
					return boom
				}
				return c.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "etcd") {
		t.Fatalf("err=%v", err)
	}
}

func TestReconcileStorage_BadVolumeSize(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.Persistence.Size = "not-a-size"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err == nil {
		t.Fatal("expected parse size error")
	}
}

func TestReconcileAll_StorageErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	h.Plat.TCM.Enabled = false
	// etcd count already 1 from testHandle
	h.Plat.Persistence.Size = "bad!!"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "storage") {
		t.Fatalf("err=%v", err)
	}
}

func TestAppendTrustBundle_GetError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("secret get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if key.Name == TrustBundleSecretName(h) {
					return boom
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
	_, _, _, err := AppendTrustBundle(context.Background(), c, h, nil, nil, nil)
	if err == nil {
		t.Fatal("expected trust bundle get error")
	}
}

func TestReconcileAll_ConfigmapErrorWrapped(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	cred := withClientSecret(h)
	// etcd count already 1 from testHandle
	h.Plat.Topology.RouterEnabled = false
	h.Plat.RouterEnabled = false
	h.Plat.TCM.Enabled = false
	// storage 1x1 from testHandle
	boom := fmt.Errorf("cm boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, cred).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if _, ok := obj.(*corev1.ConfigMap); ok {
					return boom
				}
				return c.Create(ctx, obj, opts...)
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	err := r.ReconcileAll(context.Background(), h)
	if err == nil || !strings.Contains(err.Error(), "configmap") {
		t.Fatalf("err=%v", err)
	}
}
