// Package adapt maps multi-CR TDB graph into SDK PlatformSpec / Handle / hooks.
package adapt

import (
	corev1 "k8s.io/api/core/v1"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/operators/tdb/hooks"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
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

func mapTCM(plat *sdktypes.PlatformSpec, tcm *tdbv1alpha1.TCMValues) {
	if tcm == nil {
		plat.TCM.Enabled = true
		plat.TCM.ReplicaCount = 1
		return
	}
	plat.TCM.Enabled = true
	if tcm.Service != nil && tcm.Service.Enabled != nil {
		plat.TCM.Enabled = *tcm.Service.Enabled
	}
	if tcm.ReplicaCount != nil && *tcm.ReplicaCount > 0 {
		plat.TCM.ReplicaCount = *tcm.ReplicaCount
	} else if plat.TCM.Enabled {
		plat.TCM.ReplicaCount = 1
	}
	plat.TCM.Resources = tcm.Resources
	plat.Resources.TCM = tcm.Resources
	plat.TCM.Placement = placementFrom(tcm.NodeSelector, tcm.Tolerations, tcm.Affinity)
	plat.TCM.TemplateLabels = tcm.TemplateLabels
	plat.TCM.TemplateAnnotations = tcm.TemplateAnnotations
	plat.TCM.PodExtras = sdkadapt.PodExtrasFields(tcm.InitContainers, tcm.Containers, tcm.Volumes, tcm.VolumeMounts, tcm.Env)
}

func placementFrom(ns map[string]string, tols []corev1.Toleration, aff *corev1.Affinity) sdktypes.PlacementSpec {
	return sdktypes.PlacementSpec{
		NodeSelector: ns,
		Tolerations:  append([]corev1.Toleration(nil), tols...),
		Affinity:     aff,
	}
}
