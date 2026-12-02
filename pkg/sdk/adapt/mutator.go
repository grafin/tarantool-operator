package adapt

import (
	corev1 "k8s.io/api/core/v1"
)

// AppCommandMutator sets container.Command for matching workload roles.
type AppCommandMutator struct {
	Command      string
	Default      string
	AllowedRoles map[string]struct{}
}

func (m *AppCommandMutator) MutateAppContainer(c *corev1.Container, role, _ string) error {
	if m == nil || c == nil {
		return nil
	}
	if len(m.AllowedRoles) > 0 {
		if _, ok := m.AllowedRoles[role]; !ok {
			return nil
		}
	}
	cmd := m.Command
	if cmd == "" {
		cmd = m.Default
	}
	if cmd == "" {
		return nil
	}
	c.Command = []string{cmd}
	return nil
}

func (m *AppCommandMutator) ExtraPodSpec(string, string) ([]corev1.Volume, []corev1.VolumeMount, []corev1.Container, error) {
	return nil, nil, nil, nil
}

func (m *AppCommandMutator) ExtraEnv(string, string) []corev1.EnvVar { return nil }
