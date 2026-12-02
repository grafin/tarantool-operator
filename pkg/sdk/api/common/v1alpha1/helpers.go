package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
)

// ManagedServiceEnabled reports whether a ManagedServiceSpec is on (defaultEnabled when Enabled is nil).
func ManagedServiceEnabled(spec *ManagedServiceSpec, defaultEnabled bool) bool {
	if spec == nil || spec.Enabled == nil {
		return defaultEnabled
	}
	return *spec.Enabled
}

// ManagedToggleEnabled reports whether a toggle is on (defaultEnabled when Enabled is nil).
func ManagedToggleEnabled(spec *ManagedServiceToggleSpec, defaultEnabled bool) bool {
	if spec == nil || spec.Enabled == nil {
		return defaultEnabled
	}
	return *spec.Enabled
}

// ManagedServiceType returns Type or ClusterIP.
func ManagedServiceType(spec *ManagedServiceSpec) string {
	if spec == nil || spec.Type == "" {
		return string(corev1.ServiceTypeClusterIP)
	}
	return spec.Type
}

// ServiceMonitorEnabled reports whether a ServiceMonitorSpec is on (defaultEnabled when Enabled is nil).
func ServiceMonitorEnabled(spec *ServiceMonitorSpec, defaultEnabled bool) bool {
	if spec == nil || spec.Enabled == nil {
		return defaultEnabled
	}
	return *spec.Enabled
}

// PrometheusRuleEnabled reports whether a PrometheusRuleSpec is on (defaultEnabled when Enabled is nil).
func PrometheusRuleEnabled(spec *PrometheusRuleSpec, defaultEnabled bool) bool {
	if spec == nil || spec.Enabled == nil {
		return defaultEnabled
	}
	return *spec.Enabled
}
