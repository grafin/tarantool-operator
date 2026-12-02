package config

import (
	"testing"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestPublishTarget_managedEtcd(t *testing.T) {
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
	out := PublishTargetFromConfigStorage(cluster.Name, "", product.Spec.ConfigStorage)
	if out.Mode != "etcd" || !out.Managed {
		t.Fatalf("%+v", out)
	}
	if out.Prefix != "/demo" {
		t.Fatalf("prefix %q", out.Prefix)
	}
}

func TestPublishTarget_externalEtcd(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	cluster.Name = "demo"
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					External: &commonv1.ExternalEtcdStorageSpec{ //nolint:gosec // test fixture secret names
						Endpoints:         []string{"https://etcd.example:2379"},
						Prefix:            "/app",
						CredentialsSecret: "etcd-creds",
						TLS:               &commonv1.TLSSpec{ExistingSecret: "etcd-tls"}, //nolint:gosec // test fixture
					},
				},
			},
		},
	}
	out := PublishTargetFromConfigStorage(cluster.Name, "", product.Spec.ConfigStorage)
	if out.Mode != "etcd" || out.Managed {
		t.Fatalf("%+v", out)
	}
	if len(out.Endpoints) != 1 || out.CredentialsSecret != "etcd-creds" || out.TLSSecret != "etcd-tls" {
		t.Fatalf("%+v", out)
	}
}

func TestEtcdRuntimeFromConfigStorage_managed(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	cluster.Name = "c1"
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					Managed: &commonv1.ManagedEtcdStorageSpec{
						Replicas: 5,
						Persistence: &commonv1.EtcdPersistence{
							Size:         "10Gi",
							StorageClass: "fast",
						},
					},
				},
			},
		},
	}
	etcd, n := EtcdRuntimeFromConfigStorage(product.Spec.ConfigStorage, cluster.Name)
	if n != 5 || etcd.Prefix != "/c1" || etcd.PersistenceSize != "10Gi" {
		t.Fatalf("n=%d etcd=%+v", n, etcd)
	}
}

func TestEtcdRuntimeFromConfigStorage_external(t *testing.T) {
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Etcd: &commonv1.EtcdConfigStorageSpec{
					External: &commonv1.ExternalEtcdStorageSpec{
						Endpoints: []string{"http://e:2379"},
						Prefix:    "/x",
					},
				},
			},
		},
	}
	etcd, n := EtcdRuntimeFromConfigStorage(product.Spec.ConfigStorage, "")
	if n != 0 || len(etcd.Endpoints) != 1 || etcd.Prefix != "/x" {
		t.Fatalf("n=%d etcd=%+v", n, etcd)
	}
}

func TestPublishTarget_tarantoolManaged(t *testing.T) {
	cluster := &ttv2alpha1.TtCluster{}
	cluster.Name = "demo"
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Tarantool: &commonv1.TarantoolConfigStorageSpec{
					Managed: &commonv1.ManagedTarantoolStorageSpec{Replicas: 3, Prefix: "/cfg"},
				},
			},
		},
	}
	out := PublishTargetFromConfigStorage(cluster.Name, "", product.Spec.ConfigStorage)
	if out.Mode != PublishModeTarantool || !out.Managed || out.Prefix != "/cfg" {
		t.Fatalf("%+v", out)
	}
}

func TestConfigStorageRuntimeFromSpec_external(t *testing.T) {
	product := &tdbv1alpha1.TdbCluster{
		Spec: tdbv1alpha1.TdbClusterSpec{
			ConfigStorage: commonv1.ConfigStorageSpec{
				Tarantool: &commonv1.TarantoolConfigStorageSpec{
					External: &commonv1.ExternalTarantoolStorageSpec{
						Endpoints: []string{"tcs:3301"},
						Prefix:    "/ext",
					},
				},
			},
		},
	}
	cs, n := ConfigStorageRuntimeFromSpec(product.Spec.ConfigStorage, "")
	if n != 0 || len(cs.Endpoints) != 1 || cs.Prefix != "/ext" {
		t.Fatalf("n=%d cs=%+v", n, cs)
	}
}
