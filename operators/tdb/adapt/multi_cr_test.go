package adapt

import (
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
)

func TestAggregateMultiCR_TopologyFromConfig(t *testing.T) {
	raw := []byte(`groups:
  storages:
    replicasets:
      replicaset-storage-0:
        instances:
          a-0: {}
          a-1: {}
      replicaset-storage-1:
        instances:
          b-0: {}
  routers:
    replicasets:
      replicaset-router-0:
        instances:
          r-0: {}
`)
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			Config: &commonv1.NativeConfig{RawExtension: runtime.RawExtension{Raw: raw}},
		},
	}
	h := AggregateMultiCR(MultiCRInput{
		Cluster: &ttv2alpha1.TtCluster{},
		Product: product,
	})
	if h.Plat.Topology.StorageShards != 2 || h.Plat.Topology.StorageReplicas != 2 {
		t.Fatalf("storage topo: %+v", h.Plat.Topology)
	}
	if h.Plat.Topology.RouterShards != 1 {
		t.Fatalf("router topo: %+v", h.Plat.Topology)
	}
}

func TestAggregateMultiCR_FailoverFromConfig(t *testing.T) {
	raw := []byte(`global:
  replication:
    failover: manual
groups:
  storages:
    replicasets:
      replicaset-storage-0:
        instances:
          demo-storage-0-0: {}
`)
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			Config: &commonv1.NativeConfig{RawExtension: runtime.RawExtension{Raw: raw}},
		},
	}
	h := AggregateMultiCR(MultiCRInput{
		Cluster: &ttv2alpha1.TtCluster{},
		Product: product,
	})
	if h.Config.Failover != "manual" {
		t.Fatalf("failover: %q", h.Config.Failover)
	}
}

func TestAggregateMultiCR_NilCluster(t *testing.T) {
	if AggregateMultiCR(MultiCRInput{}) != nil {
		t.Fatal("expected nil handle")
	}
}

func TestAggregateMultiCR_GroupConfigOverlay(t *testing.T) {
	raw := []byte(`groups:
  storages:
    memtx:
      memory: 536870912
    replicasets:
      replicaset-storage-0:
        instances:
          demo-storage-0-0: {}
`)
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			Config: &commonv1.NativeConfig{RawExtension: runtime.RawExtension{Raw: raw}},
		},
	}
	h := AggregateMultiCR(MultiCRInput{
		Cluster: &ttv2alpha1.TtCluster{},
		Product: product,
	})
	if h == nil {
		t.Fatal("nil handle")
	}
	memtx, ok := h.Config.Hierarchy.Groups["storages"].(map[string]any)["memtx"].(map[string]any)
	if !ok || fmt.Sprint(memtx["memory"]) != "536870912" {
		t.Fatalf("group overlay: %+v", h.Config.Hierarchy.Groups)
	}
}

func TestAggregateMultiCR_managedEtcdTopology(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	cluster.Name = "demo"
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 3},
				},
			},
		},
	}
	h := AggregateMultiCR(MultiCRInput{Cluster: cluster, Product: product})
	if h.Plat.Topology.EtcdCount != 3 {
		t.Fatalf("etcd count %d", h.Plat.Topology.EtcdCount)
	}
	if h.Plat.Etcd.Prefix != "/demo" {
		t.Fatalf("prefix %q", h.Plat.Etcd.Prefix)
	}
	if h.Config.Publish.Mode != "etcd" || !h.Config.Publish.Managed {
		t.Fatalf("publish %+v", h.Config.Publish)
	}
}

func TestAggregateMultiCR_managedConfigStorage(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	cluster.Name = "demo"
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Tarantool: &commonv1.TarantoolConfigStorageSpec{
					Managed: &commonv1.ManagedTarantoolStorageSpec{Replicas: 3},
				},
			},
		},
	}
	h := AggregateMultiCR(MultiCRInput{Cluster: cluster, Product: product})
	if h.Plat.Topology.ConfigStorageCount != 3 {
		t.Fatalf("count %d", h.Plat.Topology.ConfigStorageCount)
	}
	if h.Config.Publish.Mode != config.PublishModeTarantool || !h.Config.Publish.Managed {
		t.Fatalf("publish %+v", h.Config.Publish)
	}
}

func TestAggregateMultiCR_BackupOpsDesire(t *testing.T) {
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			Backup: &tdbv1alpha1.BackupSpec{
				Enabled:     true,
				Schedule:    "0 22 * * *",
				Destination: "s3://b/demo",
				S3SecretRef: "demo-s3",
				Retention:   7,
			},
		},
	}
	h := AggregateMultiCR(MultiCRInput{
		Cluster: &ttv2alpha1.TtCluster{},
		Product: product,
	})
	if !h.Ops.Backup.Enabled {
		t.Fatal("backup not enabled")
	}
	if h.Ops.Backup.Destination != "s3://b/demo" || h.Ops.Backup.S3SecretRef != "demo-s3" {
		t.Fatalf("backup fields: %+v", h.Ops.Backup)
	}
	if h.Ops.Backup.Schedule != "0 22 * * *" || h.Ops.Backup.Retention != 7 {
		t.Fatalf("schedule/retention: %+v", h.Ops.Backup)
	}
}

func TestAggregateMultiCR_StorageGroupConfigMerge(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			Config: &commonv1.NativeConfig{RawExtension: runtime.RawExtension{Raw: []byte(`groups:
  storages:
    replicasets:
      replicaset-storage-0:
        instances:
          demo-storage-0-0: {}
`)}},
		},
	}
	hot := &tdbv1alpha1.TdbStorage{
		ObjectMeta: metav1.ObjectMeta{Name: "hot"},
		Spec: tdbv1alpha1.TdbStorageSpec{
			StorageGroupOverlay: commonv1.StorageGroupOverlay{
				Config: &commonv1.NativeConfig{RawExtension: runtime.RawExtension{Raw: []byte(`memtx:
  memory: 1073741824
`)}},
			},
		},
	}
	h := AggregateMultiCR(MultiCRInput{
		Cluster:  cluster,
		Product:  product,
		Storages: []*tdbv1alpha1.TdbStorage{hot},
	})
	if h == nil {
		t.Fatal("nil handle")
	}
	hotGroup, ok := h.Config.Hierarchy.Groups["hot"].(map[string]any)
	if !ok || hotGroup["memtx"] == nil {
		t.Fatalf("storage group config: %+v", h.Config.Hierarchy.Groups)
	}
}
