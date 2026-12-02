package edition

import (
	"fmt"
	"strings"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
)

// AllowedDeliveryModes returns configDelivery.type values permitted for an edition.
func AllowedDeliveryModes(ed Edition) []string {
	if ed == EE {
		return []string{"", sdkconfig.PublishModeFile, sdkconfig.PublishModeEtcd, sdkconfig.PublishModeTarantool}
	}
	return []string{"", sdkconfig.PublishModeFile}
}

// ValidateConfigDelivery rejects delivery modes not allowed for the edition.
func ValidateConfigDelivery(ed Edition, spec commonv1.ConfigDeliverySpec) error {
	mode := strings.TrimSpace(spec.Type)
	if mode == "" {
		mode = sdkconfig.PublishModeFile
	}
	for _, allowed := range AllowedDeliveryModes(ed) {
		if allowed == "" {
			continue
		}
		if mode == allowed {
			return nil
		}
	}
	return fmt.Errorf("edition %s: spec.configDelivery.type %q is not allowed (want one of %v)", ed, mode, nonEmptyModes(AllowedDeliveryModes(ed)))
}

// ValidateConfigStorage rejects centralized storage backends not allowed for the edition.
func ValidateConfigStorage(ed Edition, spec commonv1.ConfigStorageSpec) error {
	if ed == EE {
		return ValidateIntegrity(ed, spec.Integrity)
	}
	if spec.Etcd != nil {
		return fmt.Errorf("edition %s: spec.configStorage.etcd requires EE", ed)
	}
	if spec.Tarantool != nil {
		return fmt.Errorf("edition %s: spec.configStorage.tarantool requires EE", ed)
	}
	if spec.Integrity != nil && spec.Integrity.Enabled {
		return fmt.Errorf("edition %s: spec.configStorage.integrity requires EE", ed)
	}
	return nil
}

// ValidateIntegrity rejects EE-only integrity options in CE.
func ValidateIntegrity(ed Edition, spec *commonv1.IntegritySpec) error {
	if spec == nil || !spec.Enabled {
		return nil
	}
	if ed != EE {
		return fmt.Errorf("edition %s: spec.configStorage.integrity requires EE", ed)
	}
	return nil
}

func nonEmptyModes(modes []string) []string {
	out := make([]string, 0, len(modes))
	for _, m := range modes {
		if m == "" {
			out = append(out, sdkconfig.PublishModeFile+` (default)`)
			continue
		}
		out = append(out, m)
	}
	return out
}
