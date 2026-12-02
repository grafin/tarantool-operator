package validate

import (
	"context"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
)

func ValidateTdbClusterSpec(ctx context.Context, spec tdbv1alpha1.TdbClusterSpec, imageTag string) error {
	if err := config.ValidateConfigStoragePresent(spec.ConfigStorage); err != nil {
		return err
	}
	return config.ValidateProductNativeConfig(ctx, spec.Config, imageTag)
}
