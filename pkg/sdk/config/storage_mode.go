package config

import (
	"fmt"
	"strings"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// ConfigStorageMode returns the active config storage backend (file, etcd, tarantool).
func ConfigStorageMode(cs commonv1.ConfigStorageSpec) string {
	switch {
	case cs.File != nil:
		return "file"
	case cs.Etcd != nil:
		return "etcd"
	case cs.Tarantool != nil:
		return PublishModeTarantool
	default:
		return ""
	}
}

// ConfigDeliveryMode returns config delivery type (file, etcd, tarantool).
func ConfigDeliveryMode(d commonv1.ConfigDeliverySpec) string {
	return strings.TrimSpace(d.Type)
}

// ValidateImmutableConfigStorage denies changing storage backend type on update.
func ValidateImmutableConfigStorage(old, cur commonv1.ConfigStorageSpec) error {
	oldMode, curMode := ConfigStorageMode(old), ConfigStorageMode(cur)
	if oldMode == "" || curMode == "" || oldMode == curMode {
		return nil
	}
	return fmt.Errorf("spec.configStorage type is immutable (was %q, cannot change to %q)", oldMode, curMode)
}

// ValidateImmutableConfigDelivery denies changing delivery type on update.
func ValidateImmutableConfigDelivery(old, cur commonv1.ConfigDeliverySpec) error {
	oldMode, curMode := ConfigDeliveryMode(old), ConfigDeliveryMode(cur)
	if oldMode == "" || curMode == "" || oldMode == curMode {
		return nil
	}
	return fmt.Errorf("spec.configDelivery.type is immutable (was %q, cannot change to %q)", oldMode, curMode)
}
