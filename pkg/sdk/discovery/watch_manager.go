package discovery

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// WatchManager keeps at most one etcd watch goroutine per cluster key.
type WatchManager struct {
	mu   sync.Mutex
	runs map[string]context.CancelFunc
}

// NewWatchManager creates an empty watch registry.
func NewWatchManager() *WatchManager {
	return &WatchManager{runs: map[string]context.CancelFunc{}}
}

// Ensure starts an etcd watch for key when not already running; no-op when cfg is invalid.
func (m *WatchManager) Ensure(parent context.Context, key string, cfg EtcdWatchConfig, enqueue EnqueueFunc) error {
	if m == nil {
		return nil
	}
	if strings.TrimSpace(cfg.Prefix) == "" || len(cfg.Endpoints) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[key]; ok {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	m.runs[key] = cancel
	go func() {
		defer cancel()
		defer func() {
			m.mu.Lock()
			delete(m.runs, key)
			m.mu.Unlock()
		}()
		if err := RunEtcdWatch(ctx, cfg, enqueue); err != nil && ctx.Err() == nil {
			_ = err
		}
	}()
	return nil
}

// Stop cancels a running watch for key.
func (m *WatchManager) Stop(key string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if cancel, ok := m.runs[key]; ok {
		cancel()
		delete(m.runs, key)
	}
}

// ClusterWatchKey returns a stable registry key for ns/name.
func ClusterWatchKey(namespace, name string) string {
	return fmt.Sprintf("%s/%s", namespace, name)
}
