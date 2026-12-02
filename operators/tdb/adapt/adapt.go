// Package adapt maps multi-CR TDB graph into SDK PlatformSpec / Handle / hooks.
package adapt

import (
	corev1 "k8s.io/api/core/v1"

	"tarantool-operator/operators/tdb/hooks"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// Hooks returns ProductHooks for mapped config desire.
func Hooks(cfg sdktypes.ConfigDesire) sdktypes.ProductHooks {
	return hooks.New(cfg)
}

// LabelScheme returns the TDB label scheme.
func LabelScheme() sdktypes.LabelScheme {
	return meta.DefaultLabelScheme()
}

func placementFrom(ns map[string]string, tols []corev1.Toleration, aff *corev1.Affinity) sdktypes.PlacementSpec {
	return sdktypes.PlacementSpec{
		NodeSelector: ns,
		Tolerations:  append([]corev1.Toleration(nil), tols...),
		Affinity:     aff,
	}
}
