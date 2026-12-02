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

// Merged from router_cover_test.go
func TestReconcileRouter_DisabledFromStart(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, false))
	trueVal := true
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-router", Namespace: "ns",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "v1", Kind: "ConfigMap", Name: "demo", UID: "uid-1", Controller: &trueVal,
			}},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, svc).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileRouter_TwoReplicas(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 2, true))
	h.Plat.Images.App = "app:1"
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, withClientSecret(h)).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var pods corev1.PodList
	if err := c.List(context.Background(), &pods, client.InNamespace("ns"), client.MatchingLabels{meta.LabelRole: meta.RoleRouter}); err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) != 2 {
		t.Fatalf("pods=%d", len(pods.Items))
	}
}

func TestReconcileRouter_SyncExistingPodLabels(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle(withRouter(1, 1, true))
	h.Plat.Images.App = "app:1"
	secret := withClientSecret(h)
	wantFP := WorkloadsFingerprint(h, "")
	existing := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-router-0-0", Namespace: "ns",
			Labels: map[string]string{
				meta.AppNameKey: meta.AppNameVal, meta.InstanceKey: "demo",
				meta.LabelRole: meta.RoleRouter, meta.LabelShard: "0", meta.LabelReplica: "0",
			},
			OwnerReferences: ownerRefs(h),
			Annotations: map[string]string{
				AnnotationInstanceWorkloadsFP: "stale",
				AnnotationTrustBundle:         "absent",
			},
		},
		Spec: corev1.PodSpec{
			Hostname: "demo-router-0-0", Subdomain: "demo-router",
			Containers: []corev1.Container{{
				Name: "tarantool", Image: "app:1",
				Resources: h.Plat.Router.Resources,
				Env:       append(EtcdConfigEnv(h), CredentialEnv(h)...),
			}},
		},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, secret, existing).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(ctx, h); err != nil {
		t.Fatal(err)
	}
	var got corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-router-0-0", Namespace: "ns"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Annotations[AnnotationInstanceWorkloadsFP] != wantFP {
		t.Fatalf("fp=%q want=%q", got.Annotations[AnnotationInstanceWorkloadsFP], wantFP)
	}
}

func TestReconcileRouter_DisabledDeleteServiceError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, false))
	trueVal := true
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name: "demo-router", Namespace: "ns",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "v1", Kind: "ConfigMap", Name: "demo", UID: "uid-1", Controller: &trueVal,
			}},
		},
	}
	boom := fmt.Errorf("delete router svc boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, svc).
		WithInterceptorFuncs(interceptor.Funcs{
			Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				if s, ok := obj.(*corev1.Service); ok && s.Name == "demo-router" {
					return boom
				}
				return cl.Delete(ctx, obj, opts...)
			},
		}).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(context.Background(), h); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
}

func TestReconcileRouter_AppendTrustBundleErrorOnCreate(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, true))
	h.Plat.Images.App = "app:1"
	boom := fmt.Errorf("trust bundle get boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, withClientSecret(h)).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if key.Name == TrustBundleSecretName(h) {
					return boom
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(context.Background(), h)
	if err == nil {
		t.Fatal("expected trust bundle error")
	}
}

func TestReconcileRouter_ListPodsError(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, true))
	boom := fmt.Errorf("list pods boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if _, ok := list.(*corev1.PodList); ok {
					return boom
				}
				return cl.List(ctx, list, opts...)
			},
		}).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(context.Background(), h); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
}

func TestReconcileRouter_CreateWithTLS(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	ctx := context.Background()
	h := testHandle(withRouter(1, 1, true))
	h.Plat.Images.App = "app:1"
	h.Plat.TLS.Enabled = true
	secret := withClientSecret(h)
	tlsSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-tls-certificate", Namespace: "ns"},
		Data:       map[string][]byte{"tls.crt": []byte("c"), "tls.key": []byte("k"), "ca.crt": []byte("ca")},
	}
	caSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-ca-certificate-bundle", Namespace: "ns"},
		Data:       map[string][]byte{"ca-bundle.crt": []byte("bundle")},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, secret, tlsSecret, caSecret).Build()
	if err := (&Reconciler{Client: c, Scheme: scheme}).ReconcileRouter(ctx, h); err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := c.Get(ctx, types.NamespacedName{Name: "demo-router-0-0", Namespace: "ns"}, &pod); err != nil {
		t.Fatal(err)
	}
	if len(pod.Spec.Volumes) < 2 {
		t.Fatalf("expected TLS volumes, got %d", len(pod.Spec.Volumes))
	}
}
