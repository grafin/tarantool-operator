package centralized

import (
	connect "github.com/tarantool/go-storage/v2/connect"

	sdktypes "tarantool-operator/pkg/sdk/types"
)

// Config describes how the operator publishes cluster configuration to centralized storage.
type Config struct {
	Prefix     string
	Mode       string
	Endpoints  []string
	Username   string
	Password   string
	SecretName string
	SSL        connect.SSLConfig
}

// ConfigFromPublishTarget maps SDK publish target into a delivery config.
func ConfigFromPublishTarget(t sdktypes.PublishTarget, endpoints []string) Config {
	return Config{
		Mode:       t.Mode,
		Prefix:     t.Prefix,
		Endpoints:  endpoints,
		SecretName: t.CredentialsSecret,
	}
}
