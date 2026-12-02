package workload

import (
	"context"
	"errors"
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// Merged from storage_tcm_cover_test.go
func TestReconcileTCM_RecreateOnConfigChange(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle()
	h.Plat.Images.App = "app:1"
	secret := withClientSecret(h)
	tcmSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-tcm-config", Namespace: "ns"},
		Data:       map[string][]byte{"tcm.yml": []byte("cluster: demo\n")},
	}
	existing := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-tcm-0", Namespace: "ns",
			Labels:          meta.BaseLabelsWith(meta.DefaultLabelScheme(), "demo", meta.RoleTCM),
			OwnerReferences: ownerRefs(h),
			Annotations:     map[string]string{AnnotationTCMConfigHash: "stale"},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "tcm", Image: "app:1"}}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, secret, tcmSecret, existing).Build()
	r := &Reconciler{Client: c, Scheme: scheme, MaxPodDeletesPerReconcile: 1}
	if err := r.ReconcileTCM(ctx, h); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileTCM_CreateNewPod(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle()
	h.Plat.Images.App = "app:1"
	secret := withClientSecret(h)
	tcmSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-tcm-config", Namespace: "ns"},
		Data:       map[string][]byte{"tcm.yml": []byte("cluster: demo\n")},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, secret, tcmSecret).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileTCM(ctx, h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if pod.Annotations[AnnotationTCMConfigHash] == "" {
		t.Fatal("config hash missing")
	}
}

func TestReconcileTCM_SyncExistingPod(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle()
	h.Plat.Images.App = "app:1"
	secret := withClientSecret(h)
	tcmSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-tcm-config", Namespace: "ns"},
		Data:       map[string][]byte{"tcm.yml": []byte("cluster: demo\n")},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, secret, tcmSecret).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileTCM(ctx, h); err != nil {
		t.Fatal(err)
	}
	var first corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &first); err != nil {
		t.Fatal(err)
	}
	wantHash := first.Annotations[AnnotationTCMConfigHash]
	first.Labels[meta.LabelReplica] = "9"
	if err := c.Update(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileTCM(ctx, h); err != nil {
		t.Fatal(err)
	}
	var synced corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-tcm-0", Namespace: "ns"}, &synced); err != nil {
		t.Fatal(err)
	}
	if synced.Labels[meta.LabelReplica] != "0" {
		t.Fatalf("replica=%q", synced.Labels[meta.LabelReplica])
	}
	if synced.Annotations[AnnotationTCMConfigHash] != wantHash {
		t.Fatalf("hash=%q want=%q", synced.Annotations[AnnotationTCMConfigHash], wantHash)
	}
}

func TestReconcileStorage_SyncObservedRole(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle(withShardsRF(1, 2))
	h.Plat.Images.App = "app:1"
	wantFP := WorkloadsFingerprint(h, "")
	wantRes := h.Plat.Storage.Resources
	existing := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-storage-0-1", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				meta.LabelRole: meta.RoleStorage, meta.LabelShard: "0", meta.LabelReplica: "1",
			},
			OwnerReferences: ownerRefs(h),
			Annotations: map[string]string{
				AnnotationInstanceWorkloadsFP: "stale",
				meta.AnnotationObservedRole:   meta.VShardRoleReplica,
			},
		},
		Spec: corev1.PodSpec{
			Hostname: "demo-storage-0-1", Subdomain: "demo-storage-0",
			Containers: []corev1.Container{{
				Name: "tarantool", Image: "app:1", Resources: wantRes,
				Env: append(EtcdConfigEnv(h), CredentialEnv(h)...),
			}},
			Volumes: []corev1.Volume{{
				Name: "data",
				VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data-demo-storage-0-1"},
				},
			}},
		},
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: "data-demo-storage-0-1", Namespace: "ns",
			Labels:          meta.BaseLabels("demo", meta.RoleStorage),
			OwnerReferences: ownerRefs(h),
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, existing, pvc, withClientSecret(h)).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileStorage(ctx, h); err != nil {
		t.Fatal(err)
	}
	var got corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-storage-0-1", Namespace: "ns"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Annotations[AnnotationInstanceWorkloadsFP] != wantFP {
		t.Fatalf("fp=%q want=%q", got.Annotations[AnnotationInstanceWorkloadsFP], wantFP)
	}
}

func TestReconcileStorage_ListPodsError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	boom := fmt.Errorf("list storage pods boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if _, ok := list.(*corev1.PodList); ok {
					return boom
				}
				return cl.List(ctx, list, opts...)
			},
		}).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileStorage(context.Background(), h); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
}
