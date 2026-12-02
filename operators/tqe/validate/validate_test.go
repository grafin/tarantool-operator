package validate_test

import (
	"context"
	"testing"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	"tarantool-operator/operators/tqe/validate"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestValidateGRPCRequiresCredentialsSecret(t *testing.T) {
	spec := tqev1.TqeClusterSpec{
		GRPC: &tqev1.GRPCSpec{ProducerReplicas: 1},
		ConfigStorage: commonv1.ConfigStorageSpec{
			File: &commonv1.FileConfigStorageSpec{},
		},
		Image: commonv1.ImageSpec{Repository: "tqe", Tag: "dev"},
	}
	if err := validate.ValidateTqeClusterSpec(context.Background(), spec, "dev"); err == nil {
		t.Fatal("expected error without credentialsSecret")
	}
}

func TestValidateGRPCAcceptsCredentialsSecret(t *testing.T) {
	spec := tqev1.TqeClusterSpec{
		GRPC:              &tqev1.GRPCSpec{ProducerReplicas: 1, ConsumerReplicas: 1},
		CredentialsSecret: "creds",
		ConfigStorage: commonv1.ConfigStorageSpec{
			File: &commonv1.FileConfigStorageSpec{},
		},
		Image: commonv1.ImageSpec{Repository: "tqe", Tag: "dev"},
	}
	if err := validate.ValidateTqeClusterSpec(context.Background(), spec, "dev"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateQueuesDuplicateName(t *testing.T) {
	spec := tqev1.TqeClusterSpec{
		Queues: []tqev1.QueueSpec{{Name: "a"}, {Name: "a"}},
		ConfigStorage: commonv1.ConfigStorageSpec{
			File: &commonv1.FileConfigStorageSpec{},
		},
		Image: commonv1.ImageSpec{Repository: "tqe", Tag: "dev"},
	}
	if err := validate.ValidateTqeClusterSpec(context.Background(), spec, "dev"); err == nil {
		t.Fatal("expected duplicate queue error")
	}
}
