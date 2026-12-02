package adapt_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func TestAppCommandMutator(t *testing.T) {
	m := &sdkadapt.AppCommandMutator{
		Default: "/bin/app",
		AllowedRoles: map[string]struct{}{
			sdktypes.RoleStorage: {},
		},
	}
	var c corev1.Container
	if err := m.MutateAppContainer(&c, sdktypes.RoleRouter, ""); err != nil || c.Command != nil {
		t.Fatalf("router skipped: %+v", c.Command)
	}
	if err := m.MutateAppContainer(&c, sdktypes.RoleStorage, ""); err != nil || len(c.Command) != 1 || c.Command[0] != "/bin/app" {
		t.Fatalf("storage command: %+v", c.Command)
	}
	c = corev1.Container{}
	m2 := &sdkadapt.AppCommandMutator{Command: "/override", Default: "/bin/app"}
	if err := m2.MutateAppContainer(&c, sdktypes.RoleStorage, ""); err != nil || c.Command[0] != "/override" {
		t.Fatalf("command override: %+v", c.Command)
	}
}
