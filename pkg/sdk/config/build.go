package config

import (
	"fmt"

	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// BuildDocumentMap builds the operator-owned config document (before user overlays).
func BuildDocumentMap(h *cluster.Handle, hooks sdktypes.ProductHooks) (map[string]any, error) {
	if hooks == nil {
		hooks = h.Hooks
	}
	doc := CollectComputed(h, hooks)
	if aug, err := CollectProductAugment(h, hooks); err != nil {
		return nil, fmt.Errorf("config augment: %w", err)
	} else if len(aug) > 0 {
		doc = deepMergeMaps(doc, aug)
	}
	return doc, nil
}

func applyAugmenter(h *cluster.Handle, doc map[string]any) error {
	if h == nil || h.Augmenter == nil || doc == nil {
		return nil
	}
	return h.Augmenter.AugmentConfig(doc)
}
