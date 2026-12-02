package config

import (
	"context"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func TestValidateConfigHierarchySpec_AllowsGroupTopology(t *testing.T) {
	cfg := &commonv1.ConfigHierarchySpec{
		Groups: &runtime.RawExtension{Raw: []byte(`{"storages":{"replicasets":{"replicaset-storage-0":{"instances":{"x-0":{}}}}}}`)},
	}
	if err := ValidateConfigHierarchySpec(cfg); err != nil {
		t.Fatalf("err=%v", err)
	}
}

func TestValidateConfigHierarchySpec_AllowedGlobal(t *testing.T) {
	cfg := &commonv1.ConfigHierarchySpec{
		Global: &runtime.RawExtension{Raw: []byte(`{"log":{"level":"verbose"}}`)},
	}
	if err := ValidateConfigHierarchySpec(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateConfigHierarchySchema_InvalidType(t *testing.T) {
	cfg := &commonv1.ConfigHierarchySpec{
		Global: &runtime.RawExtension{Raw: []byte(`{"log":{"level":42}}`)},
	}
	err := ValidateConfigHierarchySchema(context.Background(), cfg, "3.3.3")
	if err == nil {
		t.Fatal("expected schema validation error")
	}
	if !IsInvalidConfig(WrapValidationError(err)) && !IsInvalidConfig(err) {
		t.Fatalf("expected InvalidConfig, got %T: %v", err, err)
	}
}

func TestValidateConfigHierarchySchema_AllowedGlobal(t *testing.T) {
	cfg := &commonv1.ConfigHierarchySpec{
		Global: &runtime.RawExtension{Raw: []byte(`{"log":{"level":"verbose"}}`)},
	}
	if err := ValidateConfigHierarchy(context.Background(), cfg, "3.3.3"); err != nil {
		t.Fatal(err)
	}
}

func TestWrapValidationError_KeyPath(t *testing.T) {
	h := fixtureHandle("demo", true, 1, 1, 1, 1)
	h.Config.Hierarchy.Global = map[string]any{
		"log": map[string]any{"level": 42},
	}
	err := ValidateGoconfYAML(context.Background(), h, testHooks{bootstrap: true})
	if err == nil {
		t.Fatal("expected validation error")
	}
	wrapped := WrapValidationError(err)
	if !IsInvalidConfig(wrapped) {
		t.Fatalf("expected InvalidConfigError, got %T", wrapped)
	}
	if wrapped.Error() == "" || !strings.Contains(wrapped.Error(), "invalid config") {
		t.Fatalf("expected invalid config message: %q", wrapped.Error())
	}
}
