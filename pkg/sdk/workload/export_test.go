package workload

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/operators/tdb/hooks"
)

func TestExportWrappers(t *testing.T) {
	t.Parallel()
	h := testHandle()
	product := &tdbv1alpha1.TdbCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "demo"},
		Spec: tdbv1alpha1.TdbClusterSpec{
			ExternalReplication: &tdbv1alpha1.ExternalReplicationSpec{
				Enabled: true, Strategy: tdbv1alpha1.ExtReplStrategySideGroup, Endpoints: []string{"r:3301"},
			},
		},
	}
	h.Augmenter = hooks.NewExtReplAugmenterFromProduct(product)
	if h.Augmenter.FingerprintExtra() == "" {
		t.Fatal("augmenter fingerprint")
	}
	if ServiceFQDN("svc", "ns") != "svc.ns.svc.cluster.local." {
		t.Fatal("service fqdn")
	}
	if PodServiceFQDN("pod", "headless", "ns") != "pod.headless.ns.svc.cluster.local." {
		t.Fatal("pod service fqdn")
	}
}
