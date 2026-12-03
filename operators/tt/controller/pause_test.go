package controller

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"

	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkcluster "tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload"
)

const pauseNS = "ns"

func pauseScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := ttv2alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func pausedTt(name string, paused bool) *ttv2alpha1.TtCluster {
	tt := &ttv2alpha1.TtCluster{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: pauseNS}}
	if paused {
		tt.Annotations = map[string]string{platform.AnnReconciliationLoop: "disabled"}
	}
	return tt
}

func pauseTtClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	return fake.NewClientBuilder().WithScheme(pauseScheme(t)).
		WithStatusSubresource(&ttv2alpha1.TtCluster{}, &ttv2alpha1.TtReplicaset{}).
		WithObjects(objs...).Build()
}

func TestTtCluster_PausedSkipsPipeline(t *testing.T) {
	t.Parallel()
	c := pauseTtClient(t, pausedTt("demo", true))
	built := false
	r := &TtClusterReconciler{
		Client: c, Scheme: c.Scheme(),
		Pipeline: ClusterPipelineRunner{
			Client: c, Scheme: c.Scheme(),
			Wiring: ClusterWiring{
				BuildCluster: func(context.Context, client.Client, *ttv2alpha1.TtCluster) (*sdkcluster.Handle, bool, error) {
					built = true
					return nil, true, nil
				},
			},
		},
	}
	res, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: pauseNS, Name: "demo"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsZero() {
		t.Fatalf("result = %+v, want none", res)
	}
	if built {
		t.Fatal("the pipeline must not run while paused")
	}
	var got ttv2alpha1.TtCluster
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: pauseNS, Name: "demo"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status.Phase != "ReconcilePaused" {
		t.Fatalf("phase = %q", got.Status.Phase)
	}
}

func TestTtCluster_NotPausedRunsPipeline(t *testing.T) {
	t.Parallel()
	c := pauseTtClient(t, pausedTt("demo", false))
	built := false
	r := &TtClusterReconciler{
		Client: c, Scheme: c.Scheme(),
		Pipeline: ClusterPipelineRunner{
			Client: c, Scheme: c.Scheme(),
			Wiring: ClusterWiring{
				BuildCluster: func(context.Context, client.Client, *ttv2alpha1.TtCluster) (*sdkcluster.Handle, bool, error) {
					built = true
					return nil, true, nil
				},
			},
		},
	}
	_, _ = r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: pauseNS, Name: "demo"}})
	if !built {
		t.Fatal("control case: the pipeline must run when not paused")
	}
}

func TestTtReplicaset_PausedSkipsWorkloads(t *testing.T) {
	t.Parallel()
	rs := &ttv2alpha1.TtReplicaset{
		ObjectMeta: metav1.ObjectMeta{Name: "s-0", Namespace: pauseNS},
		Spec:       ttv2alpha1.TtReplicasetSpec{ClusterName: "demo", Group: "storages", Replicas: 1},
	}
	c := pauseTtClient(t, pausedTt("demo", true), rs)
	built := false
	r := &TtReplicasetReconciler{
		Client: c, Scheme: c.Scheme(),
		Wiring: ReplicasetWiring{
			Build: func(context.Context, client.Client, *ttv2alpha1.TtCluster, *ttv2alpha1.TtReplicaset) (*sdkcluster.Handle, string, workload.ReplicasetPersistence, error) {
				built = true
				return nil, "", workload.ReplicasetPersistence{}, nil
			},
		},
	}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: pauseNS, Name: "s-0"}}); err != nil {
		t.Fatal(err)
	}
	if built {
		t.Fatal("pods must not be reconciled while the cluster is paused")
	}
}

func TestTtReplicaset_ClusterResumeRequeuesItsReplicasets(t *testing.T) {
	t.Parallel()
	mk := func(name, cluster string) *ttv2alpha1.TtReplicaset {
		return &ttv2alpha1.TtReplicaset{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: pauseNS},
			Spec:       ttv2alpha1.TtReplicasetSpec{ClusterName: cluster},
		}
	}
	c := fake.NewClientBuilder().WithScheme(pauseScheme(t)).
		WithIndex(&ttv2alpha1.TtReplicaset{}, ttClusterIndexName, func(o client.Object) []string {
			return []string{o.(*ttv2alpha1.TtReplicaset).Spec.ClusterName}
		}).
		WithObjects(mk("s-0", "demo"), mk("s-1", "demo"), mk("o-0", "other")).Build()
	r := &TtReplicasetReconciler{Client: c}
	reqs := r.mapClusterToReplicasets(context.Background(), pausedTt("demo", false))
	got := map[string]bool{}
	for _, q := range reqs {
		got[q.Name] = true
	}
	if len(got) != 2 || !got["s-0"] || !got["s-1"] {
		t.Fatalf("requests = %v, want s-0 and s-1 only", reqs)
	}
}

func TestPauseChangedPredicate(t *testing.T) {
	t.Parallel()
	p := pauseChanged()
	upd := func(a, b bool) event.UpdateEvent {
		return event.UpdateEvent{ObjectOld: pausedTt("demo", a), ObjectNew: pausedTt("demo", b)}
	}
	if !p.Update(upd(true, false)) || !p.Update(upd(false, true)) {
		t.Fatal("a pause flip must pass")
	}
	if p.Update(upd(false, false)) || p.Update(upd(true, true)) {
		t.Fatal("an update without a pause flip must not pass")
	}
	if p.Create(event.CreateEvent{Object: pausedTt("demo", true)}) {
		t.Fatal("create must not pass")
	}
}

func sinkFor(t *testing.T, c client.Client, name string) *pipelineStatusSink {
	t.Helper()
	var tt ttv2alpha1.TtCluster
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: pauseNS, Name: name}, &tt); err != nil {
		t.Fatal(err)
	}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: pauseNS, Name: name}}
	runner := &ClusterPipelineRunner{Client: c, Scheme: c.Scheme()}
	return &pipelineStatusSink{runner: runner, ctx: context.Background(), req: req, cluster: &tt}
}

func statusOf(t *testing.T, c client.Client, name string) ttv2alpha1.TtClusterStatus {
	t.Helper()
	var tt ttv2alpha1.TtCluster
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: pauseNS, Name: name}, &tt); err != nil {
		t.Fatal(err)
	}
	return tt.Status
}

func TestSink_SetFailedFillsFailure(t *testing.T) {
	t.Parallel()
	c := pauseTtClient(t, pausedTt("demo", false))
	s := sinkFor(t, c, "demo")
	if err := s.SetFailed("WorkloadFailed", "create pod: boom", sdktypes.ObjectRef{Kind: "Pod", Name: "s-0-0"}); err != nil {
		t.Fatal(err)
	}
	st := statusOf(t, c, "demo")
	if st.Failure == nil {
		t.Fatal("status.failure not set")
	}
	f := st.Failure
	if f.Reason != "WorkloadFailed" || f.Message != "create pod: boom" || f.Fix == "" ||
		f.ObjectKind != "Pod" || f.ObjectName != "s-0-0" {
		t.Fatalf("failure = %+v", f)
	}
	if st.Phase != ttPhaseFailed {
		t.Fatalf("phase = %q", st.Phase)
	}
}

func TestSink_ProgressAndReadyClearFailure(t *testing.T) {
	t.Parallel()
	for name, clear := range map[string]func(*pipelineStatusSink) error{
		"progressing": func(s *pipelineStatusSink) error { return s.SetProgressing("Rebalancing", "x", 0, 0) },
		"ready":       func(s *pipelineStatusSink) error { return s.SetReady("ok", 1, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := pauseTtClient(t, pausedTt("demo", false))
			s := sinkFor(t, c, "demo")
			if err := s.SetFailed("WorkloadFailed", "boom"); err != nil {
				t.Fatal(err)
			}
			if err := clear(s); err != nil {
				t.Fatal(err)
			}
			if st := statusOf(t, c, "demo"); st.Failure != nil {
				t.Fatalf("failure not cleared: %+v", st.Failure)
			}
		})
	}
}

func TestTtCluster_PausedClearsFailure(t *testing.T) {
	t.Parallel()
	tt := pausedTt("demo", true)
	tt.Status.Failure = &commonv1.FailureStatus{Reason: "WorkloadFailed", Message: "old"}
	c := pauseTtClient(t, tt)
	r := &TtClusterReconciler{Client: c, Scheme: c.Scheme()}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: pauseNS, Name: "demo"}}); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(t, c, "demo"); st.Failure != nil {
		t.Fatalf("a paused cluster must not show a stale failure: %+v", st.Failure)
	}
}
