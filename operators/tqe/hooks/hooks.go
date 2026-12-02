package tqe

import (
	"tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
)

// Default product knobs for Tarantool Queue Enterprise (helm-chart-tqe).
const (
	DefaultEtcdPrefix  = "/tqe"
	DefaultImage       = "message-queue-ee:latest"
	DefaultAppCommand  = "/message-queue-ee/tarantool"
	DefaultBucketCount = 30000

	ProducerUser = "tqe_producer_user"
	ConsumerUser = "tqe_consumer_user"
	ProducerRole = "tqe_producer"
	ConsumerRole = "tqe_consumer"
	permExecute  = "execute"
)

// Extensions is TQE-private Handle.Product data (gRPC addon desire).
type Extensions struct {
	GRPC tqev1.GRPCSpec
}

type Hooks struct {
	Queues []tqev1.QueueSpec
}

var _ sdktypes.ProductHooks = Hooks{}

func (h Hooks) RolesCfg() map[string]any {
	out := config.MetricsExportRolesCfg()
	if len(h.Queues) == 0 {
		return out
	}
	queues := make([]map[string]any, 0, len(h.Queues))
	for _, q := range h.Queues {
		if q.Name == "" {
			continue
		}
		entry := map[string]any{"name": q.Name}
		if q.DeduplicationMode != "" {
			entry["deduplication_mode"] = q.DeduplicationMode
		}
		queues = append(queues, entry)
	}
	if len(queues) == 0 {
		return out
	}
	out["roles.tqe-storage"] = map[string]any{"queues": queues}
	return out
}

func (h Hooks) ExtraUsers() []sdktypes.CredentialUser {
	univ := true
	return []sdktypes.CredentialUser{
		{
			Name:  ProducerUser,
			Roles: []string{ProducerRole},
			Privileges: []sdktypes.CredentialPrivilege{
				{Permissions: []string{permExecute}, Universe: &univ},
				{Permissions: []string{"read", "write"}, Spaces: []string{}},
			},
		},
		{
			Name:  ConsumerUser,
			Roles: []string{ConsumerRole},
			Privileges: []sdktypes.CredentialPrivilege{
				{Permissions: []string{permExecute}, Universe: &univ},
				{Permissions: []string{"read"}, Spaces: []string{}},
			},
		},
	}
}

func (h Hooks) ShardingRoles(group string) []string {
	return sdktypes.VshardShardingRoles(group)
}

func (h Hooks) BootstrapEnabled() bool { return true }

func (h Hooks) ProductConfigDefaults() map[string]any { return nil }

func (h Hooks) ConfigFingerprintExtra() string { return "tqe" }
