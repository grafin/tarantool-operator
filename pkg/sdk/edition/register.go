package edition

import (
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"tarantool-operator/pkg/sdk/edition/ee"
	"tarantool-operator/pkg/sdk/runtime/observe/static"
)

func NewRegistry(ed Edition, c client.Client) Registry {
	reg := Registry{
		Edition: CE,
		Caps: Capabilities{
			Observer: &static.Observer{Client: c},
		},
	}
	if ParseEdition(string(ed)) == EE {
		reg.Edition = EE
		reg.EE = ee.NewHooks(c)
	}
	return reg
}

// ParseEdition normalizes edition flags/env (default CE).
func ParseEdition(raw string) Edition {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(EE):
		return EE
	default:
		return CE
	}
}
