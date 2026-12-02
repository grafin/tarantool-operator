package topology_test

import (
	"testing"

	"tarantool-operator/pkg/sdk/topology"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestDesiredClusterPods(t *testing.T) {
	plat := sdktypes.PlatformSpec{
		Topology: sdktypes.TopologySpec{
			StorageShards:   2,
			StorageReplicas: 2,
			RouterEnabled:   true,
			RouterShards:    1,
			RouterReplicas:  1,
			EtcdCount:       3,
		},
		TCM: sdktypes.TCMSpec{Enabled: true, ReplicaCount: 1},
	}
	const wantPods = 2*2 + 1*1 + 3 + 1
	got := topology.DesiredClusterPods(plat)
	if got != wantPods {
		t.Fatalf("got %d want %d", got, wantPods)
	}
	if int(topology.Int32Count(got)) != got {
		t.Fatal("Int32Count mismatch")
	}
}

func TestInt32Count(t *testing.T) {
	if topology.Int32Count(-1) != 0 || topology.Int32Count(0) != 0 {
		t.Fatal("non-positive")
	}
	if topology.Int32Count(7) != 7 {
		t.Fatal("small")
	}
}

func TestDesiredHelpersDisabledAndUnset(t *testing.T) {
	empty := sdktypes.TopologySpec{}
	if topology.DesiredStoragePods(empty) != 0 {
		t.Fatal("unset storage")
	}
	shards, rf := topology.StorageShardsRF(sdktypes.TopologySpec{})
	if shards != 0 || rf != 0 {
		t.Fatalf("partial storage %d %d", shards, rf)
	}
	if topology.DesiredRouterPods(empty) != 0 {
		t.Fatal("router disabled by default on zero value")
	}
	if topology.DesiredRouterPods(sdktypes.TopologySpec{RouterEnabled: false, RouterShards: 1, RouterReplicas: 1}) != 0 {
		t.Fatal("router disabled")
	}
	if topology.DesiredEtcdPods(empty) != 0 {
		t.Fatal("no etcd")
	}
	if topology.DesiredEtcdPods(sdktypes.TopologySpec{EtcdCount: 1}) != 1 {
		t.Fatal("etcd count")
	}
	if topology.DesiredTCMPods(sdktypes.PlatformSpec{}) != 0 {
		t.Fatal("no tcm")
	}
	if topology.DesiredTCMPods(sdktypes.PlatformSpec{TCM: sdktypes.TCMSpec{Enabled: false}}) != 0 {
		t.Fatal("tcm disabled")
	}
	if topology.DesiredTCMPods(sdktypes.PlatformSpec{TCM: sdktypes.TCMSpec{Enabled: true, ReplicaCount: 3}}) != 3 {
		t.Fatal("tcm replicaCount")
	}
	if topology.DesiredTCMPods(sdktypes.PlatformSpec{TCM: sdktypes.TCMSpec{Enabled: true}}) != 1 {
		t.Fatal("tcm default replica")
	}
}

func TestRouterDesiredAndEtcdCount(t *testing.T) {
	t.Parallel()
	topo := sdktypes.TopologySpec{
		RouterEnabled:  true,
		RouterShards:   2,
		RouterReplicas: 3,
		EtcdCount:      5,
	}
	rs, rr, en := topology.RouterDesired(topo)
	if rs != 2 || rr != 3 || !en {
		t.Fatalf("router %d %d %v", rs, rr, en)
	}
	if topology.EtcdCount(topo) != 5 {
		t.Fatal("etcd")
	}
}

func TestInt32Count_overflow(t *testing.T) {
	t.Parallel()
	if topology.Int32Count(1<<31) != 2147483647 {
		t.Fatalf("overflow clamp got %d", topology.Int32Count(1<<31))
	}
}
