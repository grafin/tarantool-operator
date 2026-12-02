// Package meta is a leaf SDK package: ports, DNS FQDN helpers, role name constants.
// It must not import product API kinds. Label keys come from platform.Scheme.
package meta

import (
	"fmt"

	"tarantool-operator/pkg/sdk/platform"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

const (
	RoleStorage = "storage"
	RoleRouter  = "router"
	RoleEtcd    = "etcd"
	RoleTCM     = "tcm"
	// RoleConfigStorage is the Tarantool config.storage central store (EE).
	RoleConfigStorage = "config-storage"

	DefaultAppPort     = int32(3301)
	DefaultMetricsPort = int32(8082) // roles.metrics-export HTTP (TCM uses 8081)
	DefaultTCMPort     = int32(8081)
	DefaultEtcdPort    = int32(2379)

	TLSMountPath = "/etc/tarantool/tls"
)

// ServiceFQDN returns an absolute in-cluster Service DNS name (trailing dot).
func ServiceFQDN(name, namespace string) string {
	return fmt.Sprintf("%s.%s.svc.cluster.local.", name, namespace)
}

// PodServiceFQDN returns absolute pod DNS under a headless Service (trailing dot).
func PodServiceFQDN(podName, headlessSvc, namespace string) string {
	return fmt.Sprintf("%s.%s.%s.svc.cluster.local.", podName, headlessSvc, namespace)
}

// BaseLabels returns app/instance/role labels using the product LabelScheme.
func BaseLabels(scheme sdktypes.LabelScheme, instance, role string) map[string]string {
	out := map[string]string{}
	if scheme.AppNameKey != "" {
		out[scheme.AppNameKey] = scheme.AppNameVal
	}
	if scheme.InstanceKey != "" {
		out[scheme.InstanceKey] = instance
	}
	out[platform.LabelRole] = role
	return out
}
