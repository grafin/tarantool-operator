package validate

import (
	"context"
	"fmt"
	"strings"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	"tarantool-operator/pkg/sdk/config"
)

func ValidateTqeClusterSpec(ctx context.Context, spec tqev1.TqeClusterSpec, imageTag string) error {
	if err := config.ValidateConfigStoragePresent(spec.ConfigStorage); err != nil {
		return err
	}
	if err := validateQueues(spec.Queues); err != nil {
		return err
	}
	if err := validateGRPC(spec); err != nil {
		return err
	}
	return config.ValidateProductNativeConfig(ctx, spec.Config, imageTag)
}

func ValidateTqeClusterUpdate(old, cur tqev1.TqeClusterSpec) error {
	return config.ValidateImmutableConfigStorage(old.ConfigStorage, cur.ConfigStorage)
}

func validateGRPC(spec tqev1.TqeClusterSpec) error {
	grpc := spec.GRPC
	if grpc == nil {
		return nil
	}
	needProducer := grpc.ProducerReplicas > 0 || pubsubEnabled(grpc)
	needConsumer := grpc.ConsumerReplicas > 0 || grpc.ConsumerCapacity > 0 || pubsubEnabled(grpc)
	if needProducer && strings.TrimSpace(spec.CredentialsSecret) == "" {
		return fmt.Errorf("grpc producer requires spec.credentialsSecret")
	}
	if needConsumer && strings.TrimSpace(spec.CredentialsSecret) == "" {
		return fmt.Errorf("grpc consumer requires spec.credentialsSecret")
	}
	return nil
}

func pubsubEnabled(grpc *tqev1.GRPCSpec) bool {
	if grpc == nil || grpc.PubSub == nil {
		return false
	}
	if grpc.PubSub.Enabled != nil {
		return *grpc.PubSub.Enabled
	}
	return grpc.PubSub.Replicas > 0
}
