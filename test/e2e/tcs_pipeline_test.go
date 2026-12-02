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
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"tarantool-operator/operators/tcs/adapt"
	"tarantool-operator/operators/tcs/addons"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsh "tarantool-operator/operators/tcs/hooks"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/pipeline"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func tcsScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = tcsv1.AddToScheme(s)
	_ = ttv2alpha1.AddToScheme(s)
	_ = appsv1.AddToScheme(s)
	_ = corev1.AddToScheme(s)
	return s
}

func TestTCS_PipelineAddonsCreateScheduler(t *testing.T) {
	scheme := tcsScheme(t)
	enabled := true
	product := &tcsv1.TcsCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "cs1", Namespace: "ns", UID: "uid-cs1"},
		Spec: tcsv1.TcsClusterSpec{
			Image: commonv1.ImageSpec{Repository: "tcs", Tag: "dev"},
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 2},
				},
			},
			Scheduler: &tcsv1.SchedulerSpec{
				Enabled:  &enabled,
				Replicas: 1,
				Port:     9999,
			},
		},
	}
	ttCluster := &ttv2alpha1.TtCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "cs1", Namespace: "ns"},
		Spec: ttv2alpha1.TtClusterSpec{
			ConfigDelivery: commonv1.ConfigDeliverySpec{Type: "file"},
		},
	}
	aggregators := []*tcsv1.TcsAggregator{{
		ObjectMeta: metav1.ObjectMeta{Name: "cs1-aggregator", Namespace: "ns"},
		Spec: tcsv1.TcsAggregatorSpec{
			ClusterRef:      commonv1.ClusterRef{ClusterName: "cs1"},
			StorageTopology: commonv1.StorageTopology{Replicasets: 1, Replicas: 1},
		},
	}}
	replicasets := []ttv2alpha1.TtReplicaset{
		{ObjectMeta: metav1.ObjectMeta{Name: "cs1-storage-0", Namespace: "ns"}, Spec: ttv2alpha1.TtReplicasetSpec{Group: "storages", Replicas: 1, ClusterName: "cs1"}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(product, ttCluster).Build()
	h := adapt.AggregateMultiCR(adapt.MultiCRInput{
		Cluster: ttCluster, Product: product, Aggregators: aggregators, Replicasets: replicasets,
	})
	pipe := &pipeline.Reconciler{Options: sdktypes.PipelineOptions{
		Client:  c,
		Scheme:  scheme,
		Hooks:   h.Hooks,
		Labels:  h.Labels,
		Mutator: h.Mutator,
		Sink:    nopSink{},
		Addons:  &addons.MultiCR{Client: c, Scheme: scheme, Product: product},
	}}
	if _, err := pipe.Reconcile(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	dep := &appsv1.Deployment{}
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "cs1-scheduler"}, dep); err != nil {
		t.Fatal(err)
	}
	if dep.Spec.Replicas == nil || *dep.Spec.Replicas != 1 {
		t.Fatalf("scheduler replicas=%v", dep.Spec.Replicas)
	}
	if len(dep.Spec.Template.Spec.Containers) == 0 ||
		dep.Spec.Template.Spec.Containers[0].Command[0] != tcsh.DefaultSchedulerBin {
		t.Fatalf("command %+v want %s", dep.Spec.Template.Spec.Containers, tcsh.DefaultSchedulerBin)
	}
	cm := &corev1.ConfigMap{}
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "cs1-configmap-scheduler"}, cm); err != nil {
		t.Fatal(err)
	}
	if cm.Data["config-scheduler.yml"] == "" {
		t.Fatal("empty scheduler config")
	}
	svc := &corev1.Service{}
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "cs1-scheduler"}, svc); err != nil {
		t.Fatal(err)
	}
	if svc.Spec.Ports[0].Port != 9999 {
		t.Fatalf("port=%d", svc.Spec.Ports[0].Port)
	}
	if h.Config.ManualLeaders["storages/replicaset-storage-0"] == "" {
		t.Fatalf("manual leaders %+v", h.Config.ManualLeaders)
	}
}
