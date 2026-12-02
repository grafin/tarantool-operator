package workload

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"tarantool-operator/pkg/sdk/network"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// Merged from services_test.go
func TestReconcileManagedServices_RouterAccessAndMetrics(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, true))
	h.Plat.ManagedServices.Router = sdktypes.ManagedServiceSpec{
		Enabled: true,
		Type:    "LoadBalancer",
		Annotations: map[string]string{
			"service.beta.kubernetes.io/aws-load-balancer-type": "nlb",
		},
	}
	h.Plat.ManagedServices.Metrics = sdktypes.ManagedServiceSpec{
		Enabled: true,
		Type:    "ClusterIP",
	}
	h.Plat.ManagedServices.RouterHeadless.Annotations = map[string]string{"dns.custom": "true"}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}

	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileManagedServices(context.Background(), h); err != nil {
		t.Fatal(err)
	}

	var headless corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router", Namespace: "ns"}, &headless); err != nil {
		t.Fatal(err)
	}
	if headless.Spec.ClusterIP != corev1.ClusterIPNone {
		t.Fatalf("headless ClusterIP=%s", headless.Spec.ClusterIP)
	}
	if headless.Annotations["dns.custom"] != "true" {
		t.Fatalf("headless ann=%v", headless.Annotations)
	}

	var access corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-access", Namespace: "ns"}, &access); err != nil {
		t.Fatal(err)
	}
	if access.Spec.Type != corev1.ServiceTypeLoadBalancer {
		t.Fatalf("access type=%s", access.Spec.Type)
	}
	if access.Annotations["service.beta.kubernetes.io/aws-load-balancer-type"] != "nlb" {
		t.Fatalf("access ann=%v", access.Annotations)
	}

	var metrics corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-metrics", Namespace: "ns"}, &metrics); err != nil {
		t.Fatal(err)
	}
	if metrics.Spec.Ports[0].Port != DefaultMetricsPort {
		t.Fatalf("metrics port=%d", metrics.Spec.Ports[0].Port)
	}

	h.Plat.ManagedServices.Router.Enabled = false
	h.Plat.ManagedServices.Metrics.Enabled = false
	if err := r.ReconcileManagedServices(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-access", Namespace: "ns"}, &access); !apierrors.IsNotFound(err) {
		t.Fatalf("access should be deleted: %v", err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-metrics", Namespace: "ns"}, &metrics); !apierrors.IsNotFound(err) {
		t.Fatalf("metrics should be deleted: %v", err)
	}
}

func TestReconcileManagedServices_Additional(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, true))
	h.Plat.ManagedServices.Additional = []sdktypes.AdditionalServiceSpec{{
		Name:         "demo-router-lb",
		SelectorType: "router",
		Type:         "LoadBalancer",
		Annotations:  map[string]string{"lb": "1"},
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileManagedServices(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-lb", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Annotations[network.AnnotationManagedAdditional] != "true" {
		t.Fatalf("missing managed-additional ann: %v", svc.Annotations)
	}

	h.Plat.ManagedServices.Additional = nil
	if err := r.ReconcileManagedServices(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router-lb", Namespace: "ns"}, &svc); !apierrors.IsNotFound(err) {
		t.Fatalf("additional should be deleted: %v", err)
	}
}

func TestReconcileManagedServices_AdditionalStorageDefaultType(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.ManagedServices.Additional = []sdktypes.AdditionalServiceSpec{{
		Name:         "demo-storage-extra",
		SelectorType: "storage",
		Annotations:  map[string]string{"x": "1"},
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileManagedServices(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-extra", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Type != corev1.ServiceTypeClusterIP {
		t.Fatalf("type=%s", svc.Spec.Type)
	}
	if svc.Spec.Selector[LabelRole] != RoleStorage {
		t.Fatalf("selector=%v", svc.Spec.Selector)
	}
}

func TestReconcileRouter_HeadlessDisabledDeletesService(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle(withRouter(1, 1, true))
	h.Plat.ManagedServices.RouterHeadless.Enabled = false
	existing := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "demo-router",
			Namespace:       "ns",
			Labels:          testBaseLabels("demo", RoleRouter),
			OwnerReferences: ownerRefs(h),
		},
		Spec: corev1.ServiceSpec{ClusterIP: corev1.ClusterIPNone, Ports: []corev1.ServicePort{{Port: 3301}}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, withClientSecret(h), existing).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileRouter(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var gone corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-router", Namespace: "ns"}, &gone); !apierrors.IsNotFound(err) {
		t.Fatalf("headless should be deleted: %v", err)
	}
}

func TestReconcileStorage_HeadlessAnnotations(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	h.Plat.ManagedServices.StorageHeadless.Annotations = map[string]string{"shard-dns": "on"}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileStorage(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var svc corev1.Service
	if err := c.Get(context.Background(), types.NamespacedName{Name: "demo-storage-0", Namespace: "ns"}, &svc); err != nil {
		t.Fatal(err)
	}
	if svc.Annotations["shard-dns"] != "on" {
		t.Fatalf("ann=%v", svc.Annotations)
	}
}
