package validate_test

import (
	"context"
	"testing"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	"tarantool-operator/operators/tcs/validate"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestValidateSchedulerNegativeReplicas(t *testing.T) {
	spec := tcsv1.TcsClusterSpec{
		Scheduler: &tcsv1.SchedulerSpec{Replicas: -1},
		ConfigStorage: commonv1.ConfigStorageSpec{
			File: &commonv1.FileConfigStorageSpec{},
		},
		Image: commonv1.ImageSpec{Repository: "tcs", Tag: "dev"},
	}
	if err := validate.ValidateTcsClusterSpec(context.Background(), spec, "dev"); err == nil {
		t.Fatal("expected scheduler validation error")
	}
}

func TestValidateConfigStorageRequired(t *testing.T) {
	spec := tcsv1.TcsClusterSpec{
		Image: commonv1.ImageSpec{Repository: "tcs", Tag: "dev"},
	}
	if err := validate.ValidateTcsClusterSpec(context.Background(), spec, "dev"); err == nil {
		t.Fatal("expected configStorage validation error")
	}
}
