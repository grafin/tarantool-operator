package discovery

import (
	"context"
	"fmt"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// EtcdWatchConfig connects to etcd and watches config prefix changes.
type EtcdWatchConfig struct {
	Endpoints []string
	Prefix    string
	Username  string
	Password  string
}

// RunEtcdWatch blocks until ctx is cancelled; calls enqueue on topology events.
func RunEtcdWatch(ctx context.Context, cfg EtcdWatchConfig, enqueue EnqueueFunc) error {
	if enqueue == nil {
		return fmt.Errorf("discovery: enqueue required")
	}
	prefix := strings.TrimSpace(cfg.Prefix)
	if prefix == "" {
		return fmt.Errorf("discovery: prefix required")
	}
	endpoints := cfg.Endpoints
	if len(endpoints) == 0 {
		return fmt.Errorf("discovery: etcd endpoints required")
	}
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		Username:    cfg.Username,
		Password:    cfg.Password,
		DialTimeout: 10 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("discovery etcd client: %w", err)
	}
	defer func() { _ = cli.Close() }()

	w := NewEtcdWatcher(cli, cli, prefix, enqueue)
	return w.Run(ctx)
}
