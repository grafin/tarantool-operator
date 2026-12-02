package validate

import (
	"context"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
	"tarantool-operator/pkg/sdk/edition"
)

func ValidateTdbClusterSpec(ctx context.Context, ed edition.Edition, spec tdbv1alpha1.TdbClusterSpec, imageTag string) error {
	if err := edition.ValidateConfigStorage(ed, spec.ConfigStorage); err != nil {
		return err
	}
	if err := config.ValidateConfigStoragePresent(spec.ConfigStorage); err != nil {
		return err
	}
	return config.ValidateProductNativeConfig(ctx, spec.Config, imageTag)
}

// ValidateTdbClusterUpdate enforces immutable fields on update.
func ValidateTdbClusterUpdate(old, cur tdbv1alpha1.TdbClusterSpec) error {
	return config.ValidateImmutableConfigStorage(old.ConfigStorage, cur.ConfigStorage)
}
