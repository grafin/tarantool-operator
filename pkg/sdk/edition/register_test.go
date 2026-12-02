package edition_test

import (
	"testing"

	"tarantool-operator/pkg/sdk/edition"
	"tarantool-operator/pkg/sdk/runtime/observe/static"
)

func TestParseEdition(t *testing.T) {
	t.Parallel()
	if edition.ParseEdition("") != edition.CE {
		t.Fatal("default CE")
	}
	if edition.ParseEdition("ee") != edition.EE {
		t.Fatal("ee")
	}
	if edition.ParseEdition("CE") != edition.CE {
		t.Fatal("CE uppercase")
	}
}

func TestNewRegistry_CEObserver(t *testing.T) {
	t.Parallel()
	reg := edition.NewRegistry(edition.CE, nil)
	if reg.Edition != edition.CE {
		t.Fatalf("edition=%q", reg.Edition)
	}
	if reg.EE != nil {
		t.Fatal("CE must not register EE hooks")
	}
	if _, ok := reg.Caps.Observer.(*static.Observer); !ok {
		t.Fatalf("observer=%T", reg.Caps.Observer)
	}
}

func TestNewRegistry_EEHooks(t *testing.T) {
	t.Parallel()
	reg := edition.NewRegistry(edition.EE, nil)
	if reg.Edition != edition.EE {
		t.Fatalf("edition=%q", reg.Edition)
	}
	if reg.EE == nil {
		t.Fatal("EE hooks required")
	}
	if reg.Caps.Observer == nil {
		t.Fatal("EE inherits CE static observer")
	}
}
