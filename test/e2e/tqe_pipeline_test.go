package e2e_test

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"tarantool-operator/operators/tqe/adapt"
	"tarantool-operator/operators/tqe/addons"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/pipeline"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

type nopSink struct{}

func (nopSink) SetProgressing(string, string, int32, int32) error { return nil }
func (nopSink) SetFailed(string, string, ...sdktypes.ObjectRef) error {
	return nil
}
func (nopSink) SetReady(string, int32, int32) error { return nil }
func (nopSink) Annotate(string, string) error       { return nil }

func tqeScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = tqev1.AddToScheme(s)
	_ = ttv2alpha1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	_ = corev1.AddToScheme(s)
	return s
}

func TestTQE_PipelineAddonsCreateGRPCSTS(t *testing.T) {
	scheme := tqeScheme(t)
	product := &tqev1.TqeCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "q1", Namespace: "ns", UID: "uid-q1"},
		Spec: tqev1.TqeClusterSpec{
			Image: commonv1.ImageSpec{Repository: "tqe", Tag: "dev"},
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 1},
				},
			},
			Queues: []tqev1.QueueSpec{{Name: "orders"}},
			GRPC: &tqev1.GRPCSpec{
				ProducerReplicas: 1,
				ConsumerReplicas: 2,
				ConsumerCapacity: 1,
			},
		},
	}
	ttCluster := &ttv2alpha1.TtCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "q1", Namespace: "ns"},
		Spec: ttv2alpha1.TtClusterSpec{
			ConfigDelivery: commonv1.ConfigDeliverySpec{Type: "file"},
		},
	}
	storages := []*tqev1.TqeStorage{{
		ObjectMeta: metav1.ObjectMeta{Name: "q1-storage", Namespace: "ns"},
		Spec: tqev1.TqeStorageSpec{
			ClusterRef:      commonv1.ClusterRef{ClusterName: "q1"},
			StorageTopology: commonv1.StorageTopology{Replicasets: 2, Replicas: 1},
		},
	}}
	routers := []*tqev1.TqeRouters{{
		ObjectMeta: metav1.ObjectMeta{Name: "q1-router", Namespace: "ns"},
		Spec: tqev1.TqeRoutersSpec{
			ClusterRef:   commonv1.ClusterRef{ClusterName: "q1"},
			RoleTopology: commonv1.RoleTopology{Replicas: 1},
		},
	}}
	replicasets := []ttv2alpha1.TtReplicaset{
		{ObjectMeta: metav1.ObjectMeta{Name: "q1-storage-0", Namespace: "ns"}, Spec: ttv2alpha1.TtReplicasetSpec{Group: "storages", Replicas: 1, ClusterName: "q1"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "q1-storage-1", Namespace: "ns"}, Spec: ttv2alpha1.TtReplicasetSpec{Group: "storages", Replicas: 1, ClusterName: "q1"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "q1-router-0", Namespace: "ns"}, Spec: ttv2alpha1.TtReplicasetSpec{Group: "routers", Replicas: 1, ClusterName: "q1"}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(product, ttCluster).Build()
	h := adapt.AggregateMultiCR(adapt.MultiCRInput{
		Cluster: ttCluster, Product: product, Storages: storages, Routers: routers, Replicasets: replicasets,
	})
	pipe := &pipeline.Reconciler{Options: sdktypes.PipelineOptions{
		Client: c,
		Scheme: scheme,
		Hooks:  h.Hooks,
		Labels: h.Labels,
		Sink:   nopSink{},
		Addons: &addons.MultiCR{Client: c, Scheme: scheme, Product: product},
	}}
	if _, err := pipe.Reconcile(context.Background(), h); err != nil {
		t.Fatal(err)
	}

	want := []struct{ sts, secret string }{
		{"q1-tqe-api-producer", "q1-grpc-producer-config"},
		{"q1-tqe-api-consumer-0", "q1-grpc-consumer-config-0"},
	}
	for _, w := range want {
		sts := &appsv1.StatefulSet{}
		if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: w.sts}, sts); err != nil {
			t.Fatalf("missing STS %s: %v", w.sts, err)
		}
		sec := &corev1.Secret{}
		if err := c.Get(context.Background(), client.ObjectKey{Namespace: "ns", Name: w.secret}, sec); err != nil {
			t.Fatalf("missing Secret %s: %v", w.secret, err)
		}
		if len(sec.Data["config.yml"]) == 0 {
			t.Fatalf("empty config in %s", w.secret)
		}
		svc := &corev1.Service{}
		if err := c.Get(context.Background(), client.ObjectKey{Namespace: "ns", Name: w.sts}, svc); err != nil {
			t.Fatalf("missing SVC %s: %v", w.sts, err)
		}
	}
	sts := &appsv1.StatefulSet{}
	if err := c.Get(context.Background(), client.ObjectKey{Namespace: "ns", Name: "q1-tqe-api-consumer-0"}, sts); err != nil {
		t.Fatal(err)
	}
	if sts.Spec.Replicas == nil || *sts.Spec.Replicas != 2 {
		t.Fatalf("consumer replicas=%v", sts.Spec.Replicas)
	}
}
