package config

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestUsesEtcdConfig(t *testing.T) {
	h := &cluster.Handle{Config: sdktypes.ConfigDesire{Publish: sdktypes.PublishTarget{Mode: "etcd"}}}
	if !UsesEtcdConfig(h) {
		t.Fatal()
	}
	h.Config.Publish.Mode = "file"
	if UsesEtcdConfig(h) {
		t.Fatal()
	}
}

func TestResolveStorageDelivery_managedEndpoints(t *testing.T) {
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Config.Publish = sdktypes.PublishTarget{Mode: "etcd", Managed: true, Prefix: "/demo"}
	h.Plat.Topology.EtcdCount = 3
	r := &Reconciler{Client: fake.NewClientBuilder().Build()}
	d, cleanup, err := r.resolveStorageDelivery(t.Context(), h)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup != nil {
		cleanup()
	}
	if len(d.Endpoints) != 3 || d.Prefix != "/demo" {
		t.Fatalf("%+v", d)
	}
}

func TestResolveStorageDelivery_externalTLS(t *testing.T) {
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "etcd-tls", Namespace: "ns"},
		Data: map[string][]byte{
			"ca.crt":  []byte("ca"),
			"tls.crt": []byte("crt"),
			"tls.key": []byte("key"),
		},
	}
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Object = &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "ns"}}
	//nolint:gosec // test fixture uses dummy TLS secret name
	h.Config.Publish = sdktypes.PublishTarget{
		Mode:      "etcd",
		Prefix:    "/app",
		Endpoints: []string{"https://etcd:2379"},
		TLSSecret: "etcd-tls",
	}
	r := &Reconciler{Client: fake.NewClientBuilder().WithObjects(sec).Build()}
	d, cleanup, err := r.resolveStorageDelivery(t.Context(), h)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if !d.SSL.Enable || d.SSL.CaFile == "" {
		t.Fatalf("%+v", d.SSL)
	}
}

func TestEtcdClientEndpoints_external(t *testing.T) {
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Plat.Etcd.Endpoints = []string{"https://ext:2379"}
	eps := EtcdClientEndpoints(h)
	if len(eps) != 1 || eps[0] != "https://ext:2379" {
		t.Fatalf("%v", eps)
	}
}

func TestUsesTarantoolStorageConfig(t *testing.T) {
	h := &cluster.Handle{Config: sdktypes.ConfigDesire{Publish: sdktypes.PublishTarget{Mode: "tarantool"}}}
	if !UsesTarantoolStorageConfig(h) {
		t.Fatal()
	}
}

func TestResolveStorageDelivery_tarantoolManaged(t *testing.T) {
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Config.Publish = sdktypes.PublishTarget{Mode: "tarantool", Managed: true, Prefix: "/demo"}
	h.Plat.Topology.ConfigStorageCount = 3
	r := &Reconciler{Client: fake.NewClientBuilder().Build()}
	d, cleanup, err := r.resolveStorageDelivery(t.Context(), h)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup != nil {
		cleanup()
	}
	if len(d.Endpoints) != 3 || d.Mode != "tarantool" {
		t.Fatalf("%+v", d)
	}
}

func TestConfigStorageClientEndpoints_external(t *testing.T) {
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Plat.ConfigStorage.Endpoints = []string{"storage-1:3301"}
	eps := ConfigStorageClientEndpoints(h)
	if len(eps) != 1 || eps[0] != "storage-1:3301" {
		t.Fatalf("%v", eps)
	}
}
