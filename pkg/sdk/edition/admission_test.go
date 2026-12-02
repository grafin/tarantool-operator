package edition_test

import (
	"testing"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
	"tarantool-operator/pkg/sdk/edition"
)

func TestAllowedDeliveryModes(t *testing.T) {
	t.Parallel()
	ce := edition.AllowedDeliveryModes(edition.CE)
	if len(ce) != 2 {
		t.Fatalf("CE modes=%v", ce)
	}
	ee := edition.AllowedDeliveryModes(edition.EE)
	if len(ee) != 4 {
		t.Fatalf("EE modes=%v", ee)
	}
}

func TestValidateConfigDelivery_CE(t *testing.T) {
	t.Parallel()
	if err := edition.ValidateConfigDelivery(edition.CE, commonv1.ConfigDeliverySpec{}); err != nil {
		t.Fatal(err)
	}
	if err := edition.ValidateConfigDelivery(edition.CE, commonv1.ConfigDeliverySpec{Type: config.PublishModeFile}); err != nil {
		t.Fatal(err)
	}
	if err := edition.ValidateConfigDelivery(edition.CE, commonv1.ConfigDeliverySpec{Type: config.PublishModeEtcd}); err == nil {
		t.Fatal("expected CE deny etcd delivery")
	}
}

func TestValidateConfigStorage_CE(t *testing.T) {
	t.Parallel()
	if err := edition.ValidateConfigStorage(edition.CE, commonv1.ConfigStorageSpec{
		File: &commonv1.FileConfigStorageSpec{},
	}); err != nil {
		t.Fatal(err)
	}
	if err := edition.ValidateConfigStorage(edition.CE, commonv1.ConfigStorageSpec{
		Etcd: &commonv1.EtcdConfigStorageSpec{Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 3}},
	}); err == nil {
		t.Fatal("expected CE deny etcd storage")
	}
	if err := edition.ValidateConfigStorage(edition.CE, commonv1.ConfigStorageSpec{
		Integrity: &commonv1.IntegritySpec{Enabled: true},
	}); err == nil {
		t.Fatal("expected CE deny integrity")
	}
}

func TestValidateConfigStorage_EE(t *testing.T) {
	t.Parallel()
	if err := edition.ValidateConfigStorage(edition.EE, commonv1.ConfigStorageSpec{
		Etcd: &commonv1.EtcdConfigStorageSpec{Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 3}},
	}); err != nil {
		t.Fatal(err)
	}
}
