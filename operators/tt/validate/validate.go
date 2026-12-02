package validate

import (
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	"tarantool-operator/pkg/sdk/config"
	"tarantool-operator/pkg/sdk/edition"
)

func ValidateTtClusterSpec(ed edition.Edition, spec ttv2alpha1.TtClusterSpec) error {
	return edition.ValidateConfigDelivery(ed, spec.ConfigDelivery)
}

// ValidateTtClusterUpdate enforces immutable fields on update.
func ValidateTtClusterUpdate(old, cur ttv2alpha1.TtClusterSpec) error {
	return config.ValidateImmutableConfigDelivery(old.ConfigDelivery, cur.ConfigDelivery)
}
