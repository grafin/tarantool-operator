package config

import (
	"fmt"
	"strings"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// ValidateConfigDelivery allows only the file delivery mode.
// An empty type means file.
func ValidateConfigDelivery(spec commonv1.ConfigDeliverySpec) error {
	mode := strings.TrimSpace(spec.Type)
	if mode == "" || mode == PublishModeFile {
		return nil
	}
	return fmt.Errorf("spec.configDelivery.type %q requires Tarantool Enterprise Edition (only %q is supported)", mode, PublishModeFile)
}

// ValidateConfigStorage rejects centralized config storage backends.
func ValidateConfigStorage(spec commonv1.ConfigStorageSpec) error {
	if spec.Etcd != nil {
		return fmt.Errorf("spec.configStorage.etcd requires Tarantool Enterprise Edition")
	}
	if spec.Tarantool != nil {
		return fmt.Errorf("spec.configStorage.tarantool requires Tarantool Enterprise Edition")
	}
	if spec.Integrity != nil && spec.Integrity.Enabled {
		return fmt.Errorf("spec.configStorage.integrity requires Tarantool Enterprise Edition")
	}
	return nil
}
