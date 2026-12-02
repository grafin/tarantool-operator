package config

import (
	"testing"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestValidateImmutableConfigStorage(t *testing.T) {
	t.Parallel()
	file := commonv1.ConfigStorageSpec{File: &commonv1.FileConfigStorageSpec{}}
	etcd := commonv1.ConfigStorageSpec{Etcd: &commonv1.EtcdConfigStorageSpec{}}
	if err := ValidateImmutableConfigStorage(file, file); err != nil {
		t.Fatalf("same mode: %v", err)
	}
	if err := ValidateImmutableConfigStorage(file, etcd); err == nil {
		t.Fatal("expected deny on storage type change")
	}
}

func TestValidateImmutableConfigDelivery(t *testing.T) {
	t.Parallel()
	old := commonv1.ConfigDeliverySpec{Type: "file"}
	cur := commonv1.ConfigDeliverySpec{Type: "etcd"}
	if err := ValidateImmutableConfigDelivery(old, old); err != nil {
		t.Fatalf("same mode: %v", err)
	}
	if err := ValidateImmutableConfigDelivery(old, cur); err == nil {
		t.Fatal("expected deny on delivery type change")
	}
}
