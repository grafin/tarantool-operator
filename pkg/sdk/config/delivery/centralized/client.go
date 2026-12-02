// Package centralized implements EE config delivery via go-storage (etcd / config.storage).
// Build-tag split (manager-ce vs manager-ee) is planned in ADR N.E.2.
package centralized

import (
	"context"
	"fmt"
	"strings"

	gostorage "github.com/tarantool/go-storage/v2"
	"github.com/tarantool/go-storage/v2/connect"
)

// Client publishes and reads cluster configuration via go-storage.
type Client struct {
	prefix    string
	mode      string
	endpoints []string
	username  string
	password  string
	ssl       connect.SSLConfig
	stor      gostorage.Storage
	cleanup   func()
}

// ConfigKeyAll returns the full storage key for the cluster config document.
func ConfigKeyAll(prefix string) string {
	p := strings.TrimSuffix(prefix, "/")
	return p + "/config/all"
}

func New(cfg Config) (*Client, error) {
	return NewFromConfig(cfg)
}

func NewFromConfig(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Prefix) == "" {
		return nil, fmt.Errorf("prefix is required")
	}
	mode := strings.TrimSpace(cfg.Mode)
	if mode == "" {
		mode = modeFile
	}
	return &Client{
		prefix:    strings.TrimSuffix(cfg.Prefix, "/"),
		mode:      mode,
		endpoints: append([]string(nil), cfg.Endpoints...),
		username:  cfg.Username,
		password:  cfg.Password,
		ssl:       cfg.SSL,
	}, nil
}

func (c *Client) Prefix() string {
	if c == nil {
		return ""
	}
	return c.prefix
}

func (c *Client) Mode() string {
	if c == nil {
		return ""
	}
	return c.mode
}

// Connect opens a go-storage backend for the delivery mode.
func (c *Client) Connect(ctx context.Context) (func(), error) {
	if c == nil {
		return nil, fmt.Errorf("centralized client is nil")
	}
	if c.stor != nil {
		return c.cleanup, nil
	}
	connectCfg := connect.Config{
		Endpoints: c.endpoints,
		Username:  c.username,
		Password:  c.password,
		SSL:       c.ssl,
	}
	var (
		stor    gostorage.Storage
		cleanup connect.CleanupFunc
		err     error
	)
	switch c.mode {
	case modeEtcd:
		stor, cleanup, err = connect.NewEtcdStorage(ctx, connectCfg)
	case modeTarantool:
		stor, cleanup, err = connect.NewTCSStorage(ctx, connectCfg)
	default:
		return nil, fmt.Errorf("centralized connect: unsupported mode %q", c.mode)
	}
	if err != nil {
		return nil, err
	}
	c.stor = stor
	if cleanup != nil {
		c.cleanup = cleanup
	}
	return c.cleanup, nil
}

func (c *Client) scopedStorage() (gostorage.Storage, error) {
	if c == nil || c.stor == nil {
		return nil, fmt.Errorf("centralized: not connected")
	}
	return gostorage.Prefixed(c.prefix, c.stor)
}
