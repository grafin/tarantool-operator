// Package meta holds shared labels, ports, and DNS helpers for workload subpackages.
// Platform label keys live in pkg/sdk/platform; this package re-exports them for workload code.
package meta

import (
	sdkmeta "tarantool-operator/pkg/sdk/meta"
	"tarantool-operator/pkg/sdk/platform"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

const (
	LabelRole                = platform.LabelRole
	LabelShard               = platform.LabelShard
	LabelReplica             = platform.LabelReplica
	LabelVShardRole          = platform.LabelVShardRole
	AnnotationObservedRole   = platform.AnnObservedRole
	AnnotationAllowScaleDown = platform.AnnAllowScaleDown
	AnnotationPodBounceAt    = platform.AnnPodBounceAt
	AnnotationPVCReplace     = platform.AnnPVCReplace
	AnnotationPVCUnusable    = platform.AnnPVCUnusable

	AppNameKey  = "app.kubernetes.io/name"
	AppNameVal  = "tarantooldb"
	InstanceKey = "app.kubernetes.io/instance"

	RoleStorage       = sdkmeta.RoleStorage
	RoleRouter        = sdkmeta.RoleRouter
	RoleEtcd          = sdkmeta.RoleEtcd
	RoleTCM           = sdkmeta.RoleTCM
	RoleConfigStorage = sdkmeta.RoleConfigStorage

	DefaultAppPort     = sdkmeta.DefaultAppPort
	DefaultMetricsPort = sdkmeta.DefaultMetricsPort
	DefaultTCMPort     = sdkmeta.DefaultTCMPort
	DefaultEtcdPort    = sdkmeta.DefaultEtcdPort

	TLSMountPath = sdkmeta.TLSMountPath

	VShardRolePrimary = "primary"
	VShardRoleReplica = "replica"

	ScaleDownPolicyForbid = "Forbid"
	ScaleDownPolicyForce  = "Force"
)

// DefaultLabelScheme is used when Handle.Labels is empty (tests / legacy paths).
func DefaultLabelScheme() sdktypes.LabelScheme {
	return platform.DefaultScheme()
}

// ServiceFQDN returns an absolute in-cluster Service DNS name (trailing dot).
func ServiceFQDN(name, namespace string) string {
	return sdkmeta.ServiceFQDN(name, namespace)
}

// PodServiceFQDN returns absolute pod DNS under a headless Service (trailing dot).
func PodServiceFQDN(podName, headlessSvc, namespace string) string {
	return sdkmeta.PodServiceFQDN(podName, headlessSvc, namespace)
}

// BaseLabels returns app/instance/role labels for owned objects using DefaultLabelScheme.
func BaseLabels(instance, role string) map[string]string {
	return sdkmeta.BaseLabels(DefaultLabelScheme(), instance, role)
}

// BaseLabelsWith returns labels using an explicit LabelScheme.
func BaseLabelsWith(scheme sdktypes.LabelScheme, instance, role string) map[string]string {
	if scheme.AppNameKey == "" {
		scheme = DefaultLabelScheme()
	}
	return sdkmeta.BaseLabels(scheme, instance, role)
}
