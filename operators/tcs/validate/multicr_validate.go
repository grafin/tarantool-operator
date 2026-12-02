package validate

import (
	"context"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
)

func ValidateTcsClusterSpec(ctx context.Context, spec tcsv1.TcsClusterSpec, imageTag string) error {
	if err := config.ValidateConfigStoragePresent(spec.ConfigStorage); err != nil {
		return err
	}
	if err := validateScheduler(spec.Scheduler); err != nil {
		return err
	}
	return config.ValidateProductNativeConfig(ctx, spec.Config, imageTag)
}

func ValidateTcsClusterUpdate(old, cur tcsv1.TcsClusterSpec) error {
	return config.ValidateImmutableConfigStorage(old.ConfigStorage, cur.ConfigStorage)
}
