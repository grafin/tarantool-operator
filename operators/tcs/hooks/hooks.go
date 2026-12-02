package tcs

import (
	"tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
)

const (
	DefaultEtcdPrefix   = "/tarantool/tcs"
	DefaultImage        = "tarantool-columnstore:latest"
	DefaultCommand      = "/tarantool_column_store/tarantool"
	DefaultSchedulerBin = "/tarantool_column_store/bin/scheduler"
	ReplicatorUser      = "replicator"
)

// Extensions is TCS-private Handle.Product data.
type Extensions struct {
	Command   string
	Scheduler tcsv1.SchedulerSpec
}

// Hooks implements ProductHooks for TCS (storage-only, manual failover).
type Hooks struct {
	AggregatorSchema map[string]any
}

var _ sdktypes.ProductHooks = Hooks{}

func (h Hooks) RolesCfg() map[string]any {
	schema := h.AggregatorSchema
	if len(schema) == 0 {
		schema = DefaultAggregatorSchema()
	}
	out := config.MetricsExportRolesCfg()
	out["app/aggregator_role"] = schema
	return out
}

func (h Hooks) ExtraUsers() []sdktypes.CredentialUser {
	return []sdktypes.CredentialUser{
		{
			Name:  ReplicatorUser,
			Roles: []string{"replication"},
			Privileges: []sdktypes.CredentialPrivilege{{
				Permissions: []string{"execute"},
			}},
		},
	}
}

// ShardingRoles returns nil — TCS storages use sharding: null (no vshard).
func (h Hooks) ShardingRoles(string) []string { return nil }

func (h Hooks) BootstrapEnabled() bool { return false }

func (h Hooks) ProductConfigDefaults() map[string]any { return nil }

func (h Hooks) ConfigFingerprintExtra() string { return "tcs" }

// DefaultAggregatorSchema is a minimal roles_cfg for app/aggregator_role (TCS JSON schema).
func DefaultAggregatorSchema() map[string]any {
	return map[string]any{
		"default_column_values_limit": 20000,
		"schema": map[string]any{
			"datafusion": map[string]any{
				"public": map[string]any{},
			},
		},
	}
}
