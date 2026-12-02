package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"tarantool-operator/pkg/sdk/cluster"
	deliverycentralized "tarantool-operator/pkg/sdk/config/delivery/centralized"
)

const (
	// ConditionConfigDrift is set when centralized storage config differs from desired state.
	ConditionConfigDrift = "ConfigDrift"
)

// ResolveStorageDelivery resolves publish delivery for storage read/watch operations.
func (r *Reconciler) ResolveStorageDelivery(ctx context.Context, h *cluster.Handle) (deliverycentralized.Config, func(), error) {
	return r.resolveStorageDelivery(ctx, h)
}

// CheckConfigDrift compares desired goconf YAML with config/all in storage.
func (r *Reconciler) CheckConfigDrift(ctx context.Context, h *cluster.Handle) (bool, string, error) {
	mode := publishMode(h)
	if mode != PublishModeEtcd && mode != PublishModeTarantool {
		return false, "", nil
	}
	desired, err := MarshalGoconfYAML(ctx, h, h.Hooks)
	if err != nil {
		return false, "", fmt.Errorf("marshal desired config: %w", err)
	}
	cfg, cleanup, err := r.resolveStorageDelivery(ctx, h)
	if err != nil {
		return false, "", err
	}
	if cleanup != nil {
		defer cleanup()
	}
	var reader *deliverycentralized.Reader
	var readerErr error
	if effectivePublishTarget(h).IntegrityEnabled {
		opts, err := r.resolveIntegrityOptions(ctx, h, effectivePublishTarget(h))
		if err != nil {
			return false, "", err
		}
		reader, readerErr = deliverycentralized.NewIntegrityReader(cfg, opts)
	} else {
		reader, readerErr = deliverycentralized.NewReader(cfg)
	}
	if readerErr != nil {
		return false, "", readerErr
	}
	stored, err := reader.ReadAll(ctx)
	if err != nil {
		return false, "", err
	}
	if len(stored) == 0 {
		return false, "", nil
	}
	if configContentDigest(stored) != configContentDigest([]byte(desired)) {
		return true, "configuration in storage differs from operator desired state (external change or TCM)", nil
	}
	return false, "", nil
}

func configContentDigest(yaml []byte) string {
	normalized := bytes.TrimSpace(yaml)
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}

// UsesCentralizedConfigStorage reports whether drift watch applies.
func UsesCentralizedConfigStorage(h *cluster.Handle) bool {
	switch strings.TrimSpace(publishMode(h)) {
	case PublishModeEtcd, PublishModeTarantool:
		return true
	default:
		return false
	}
}
