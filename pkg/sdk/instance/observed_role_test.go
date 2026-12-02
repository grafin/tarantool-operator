package instance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	instance "tarantool-operator/pkg/sdk/instance"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"tarantool-operator/pkg/sdk/cluster"
	sdkmeta "tarantool-operator/pkg/sdk/meta"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestSyncObservedRoles(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"role": instance.VShardRolePrimary})
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	labels := sdkmeta.BaseLabels(sdktypes.LabelScheme{
		AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
		InstanceKey: "app.kubernetes.io/instance",
	}, "demo", instance.RoleStorage)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-storage-0-0", Namespace: "ns", Labels: labels},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "127.0.0.1"},
	}
	// Point client at httptest by custom RoundTripper rewriting URL host — simpler: use transport that always hits srv.
	httpClient := srv.Client()
	// Override Do via custom client that ignores host: use srv URL by wrapping Transport.
	httpClient.Transport = roundTripRewrite{base: httpClient.Transport, to: srv.URL}

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, pod).Build()
	h := &cluster.Handle{
		Object: obj,
		Labels: sdktypes.LabelScheme{
			AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
			InstanceKey: "app.kubernetes.io/instance",
		},
	}
	n, err := instance.SyncObservedRoles(context.Background(), c, h, httpClient)
	if err != nil {
		t.Fatal(err)
	}
	if n < 0 {
		t.Fatal(n)
	}
	// empty list path
	empty := &cluster.Handle{
		Object: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "other"}},
		Labels: h.Labels,
	}
	if _, err := instance.SyncObservedRoles(context.Background(), c, empty, nil); err != nil {
		t.Fatal(err)
	}
}

type roundTripRewrite struct {
	base http.RoundTripper
	to   string
}

func (r roundTripRewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := http.NewRequestWithContext(req.Context(), req.Method, r.to+"/role", nil)
	if r.base == nil {
		return http.DefaultTransport.RoundTrip(u)
	}
	return r.base.RoundTrip(u)
}

func rolePod(name, role string, synced bool) *corev1.Pod {
	labels := sdkmeta.BaseLabels(sdktypes.LabelScheme{
		AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
		InstanceKey: "app.kubernetes.io/instance",
	}, "demo", instance.RoleStorage)
	if synced && role != "" {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: "ns", Labels: labels,
				Annotations: map[string]string{instance.AnnotationObservedRole: role},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1"},
		}
	}
	labels[instance.LabelVShardRole] = role
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns", Labels: labels},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.2"},
	}
}

func TestSyncObservedRoles_SkipAndPatch(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/role":
			_ = json.NewEncoder(w).Encode(map[string]string{"role": instance.VShardRoleReplica})
		case "/bad":
			_, _ = w.Write([]byte("not-json"))
		case "/unknown":
			_ = json.NewEncoder(w).Encode(map[string]string{"role": "unknown"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	pod := rolePod("demo-storage-0-0", "", false)
	pod.Status.PodIP = "127.0.0.1"
	httpClient := srv.Client()
	httpClient.Transport = roundTripRewrite{base: httpClient.Transport, to: srv.URL}

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, pod).Build()
	h := &cluster.Handle{
		Object: obj,
		Labels: sdktypes.LabelScheme{
			AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
			InstanceKey: "app.kubernetes.io/instance",
		},
	}
	n, err := instance.SyncObservedRoles(context.Background(), c, h, httpClient)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("patched=%d", n)
	}
	// already synced — no update
	synced := rolePod("demo-storage-0-1", instance.VShardRoleReplica, true)
	synced.Labels[instance.LabelVShardRole] = instance.VShardRoleReplica
	synced.Status = corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.3"}
	c2 := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, synced).Build()
	if _, err := instance.SyncObservedRoles(context.Background(), c2, h, httpClient); err != nil {
		t.Fatal(err)
	}
}

func TestSyncObservedRoles_PatchError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"role": instance.VShardRolePrimary})
	}))
	defer srv.Close()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	pod := rolePod("demo-storage-0-0", "", false)
	pod.Status.PodIP = "127.0.0.1"
	httpClient := srv.Client()
	httpClient.Transport = roundTripRewrite{base: httpClient.Transport, to: srv.URL}
	boom := fmt.Errorf("patch boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, pod).
		WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if _, ok := obj.(*corev1.Pod); ok {
					return boom
				}
				return cl.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
	h := &cluster.Handle{
		Object: obj,
		Labels: sdktypes.LabelScheme{
			AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
			InstanceKey: "app.kubernetes.io/instance",
		},
	}
	_, err := instance.SyncObservedRoles(context.Background(), c, h, httpClient)
	if err == nil {
		t.Fatal("expected patch error")
	}
}

func TestSyncObservedRoles_BadRolePayload(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{bad json"))
	}))
	defer srv.Close()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	pod := rolePod("demo-storage-0-0", "", false)
	pod.Status.PodIP = "127.0.0.1"
	httpClient := srv.Client()
	httpClient.Transport = roundTripRewrite{base: httpClient.Transport, to: srv.URL}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, pod).Build()
	h := &cluster.Handle{
		Object: obj,
		Labels: sdktypes.LabelScheme{
			AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
			InstanceKey: "app.kubernetes.io/instance",
		},
	}
	if n, err := instance.SyncObservedRoles(context.Background(), c, h, httpClient); err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestSyncObservedRoles_SkipNonRunning(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	obj := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	pod := rolePod("demo-storage-0-0", "", false)
	pod.Status.Phase = corev1.PodPending
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(obj, pod).Build()
	h := &cluster.Handle{
		Object: obj,
		Labels: sdktypes.LabelScheme{
			AppNameKey: "app.kubernetes.io/name", AppNameVal: "tarantooldb",
			InstanceKey: "app.kubernetes.io/instance",
		},
	}
	if n, err := instance.SyncObservedRoles(context.Background(), c, h, nil); err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}
