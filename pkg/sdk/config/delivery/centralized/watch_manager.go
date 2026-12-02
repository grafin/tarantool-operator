package centralized

import (
	"context"
	"strings"
	"sync"
)

// ConfigWatchManager keeps at most one config drift watch per cluster key.
type ConfigWatchManager struct {
	mu   sync.Mutex
	runs map[string]watchRun
}

type watchRun struct {
	cancel context.CancelFunc
}

func NewConfigWatchManager() *ConfigWatchManager {
	return &ConfigWatchManager{runs: map[string]watchRun{}}
}

// Ensure starts a go-storage watch on <prefix>/config/* when not already running.
func (m *ConfigWatchManager) Ensure(parent context.Context, key string, cfg Config, onChange func()) error {
	if m == nil {
		return nil
	}
	if strings.TrimSpace(cfg.Prefix) == "" || len(cfg.Endpoints) == 0 {
		return nil
	}
	mode := strings.TrimSpace(cfg.Mode)
	if mode != modeEtcd && mode != modeTarantool {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[key]; ok {
		return nil
	}
	client, err := NewFromConfig(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	run := watchRun{cancel: cancel}
	m.runs[key] = run
	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.runs, key)
			m.mu.Unlock()
		}()
		if err := client.WatchConfig(ctx, onChange); err != nil && ctx.Err() == nil {
			_ = err
		}
	}()
	return nil
}

func (m *ConfigWatchManager) Stop(key string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if run, ok := m.runs[key]; ok {
		run.cancel()
		delete(m.runs, key)
	}
}
