package addons_test

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"tarantool-operator/operators/tcs/addons"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsh "tarantool-operator/operators/tcs/hooks"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestRenderSchedulerConfig(t *testing.T) {
	cr := &tcsv1.TcsCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "cs1", Namespace: "ns"},
	}
	plat := sdktypes.PlatformSpec{Topology: sdktypes.TopologySpec{EtcdCount: 2}}
	out := addons.RenderSchedulerConfig(cr, plat, 9999)
	for _, want := range []string{
		"listen: 0.0.0.0:9999",
		"config_storage: etcd",
		"group: storages",
		"replicaset: replicaset-storage-0",
		"prefix: " + tcsh.DefaultEtcdPrefix,
		"cs1-etcd-0",
		"cs1-etcd-1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
