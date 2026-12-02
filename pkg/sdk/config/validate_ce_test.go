package config_test

import (
	"strings"
	"testing"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
)

func TestValidateConfigDelivery(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"", config.PublishModeFile, " file "} {
		if err := config.ValidateConfigDelivery(commonv1.ConfigDeliverySpec{Type: typ}); err != nil {
			t.Fatalf("type %q: %v", typ, err)
		}
	}
	for _, typ := range []string{config.PublishModeEtcd, config.PublishModeTarantool, "bogus"} {
		err := config.ValidateConfigDelivery(commonv1.ConfigDeliverySpec{Type: typ})
		if err == nil || !strings.Contains(err.Error(), "Tarantool Enterprise Edition") {
			t.Fatalf("type %q: want rejection, got %v", typ, err)
		}
	}
}

func TestValidateConfigStorage(t *testing.T) {
	t.Parallel()
	if err := config.ValidateConfigStorage(commonv1.ConfigStorageSpec{File: &commonv1.FileConfigStorageSpec{}}); err != nil {
		t.Fatal(err)
	}
	if err := config.ValidateConfigStorage(commonv1.ConfigStorageSpec{}); err != nil {
		t.Fatal(err)
	}
	if err := config.ValidateConfigStorage(commonv1.ConfigStorageSpec{Integrity: &commonv1.IntegritySpec{}}); err != nil {
		t.Fatalf("disabled integrity must pass: %v", err)
	}
	rejected := map[string]commonv1.ConfigStorageSpec{
		"etcd":      {Etcd: &commonv1.EtcdConfigStorageSpec{Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 3}}},
		"tarantool": {Tarantool: &commonv1.TarantoolConfigStorageSpec{}},
		"integrity": {Integrity: &commonv1.IntegritySpec{Enabled: true}},
	}
	for field, spec := range rejected {
		err := config.ValidateConfigStorage(spec)
		if err == nil || !strings.Contains(err.Error(), "configStorage."+field) {
			t.Fatalf("%s: want rejection, got %v", field, err)
		}
	}
}
