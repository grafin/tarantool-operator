package hooks

import (
	"tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// TDBProductHooks is the TarantoolDB ProductHooks implementation.
// Application roles and app.module live in spec.config.groups (Helm values).
type TDBProductHooks struct {
	Config sdktypes.ConfigDesire
}

var _ sdktypes.ProductHooks = TDBProductHooks{}

// New returns ProductHooks for mapped config desire.
func New(cfg sdktypes.ConfigDesire) TDBProductHooks {
	return TDBProductHooks{Config: cfg}
}

func (TDBProductHooks) RolesCfg() map[string]any {
	return config.MetricsExportRolesCfg()
}

func (TDBProductHooks) ExtraUsers() []sdktypes.CredentialUser { return nil }

func (h TDBProductHooks) ShardingRoles(group string) []string {
	return sdktypes.VshardShardingRoles(group)
}

func (h TDBProductHooks) BootstrapEnabled() bool {
	return h.Config.BootstrapEnabled
}

func (TDBProductHooks) ProductConfigDefaults() map[string]any { return nil }

func (TDBProductHooks) ConfigFingerprintExtra() string { return "" }
