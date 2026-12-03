package manager_test

import (
	"testing"

	"tarantool-operator/internal/operator/manager"
)

func TestResolveMode(t *testing.T) {
	t.Parallel()
	got, err := manager.ResolveMode("", "")
	if err != nil || got != "cntdb" {
		t.Fatalf("default got=%q err=%v", got, err)
	}
	got, err = manager.ResolveMode("", "cntdb")
	if err != nil || got != "cntdb" {
		t.Fatalf("env got=%q err=%v", got, err)
	}
	got, err = manager.ResolveMode("cntdb", "status")
	if err != nil || got != "cntdb" {
		t.Fatalf("flag wins got=%q err=%v", got, err)
	}
	if _, err := manager.ResolveMode("", "cnpg"); err == nil {
		t.Fatal("expected error for deprecated cnpg alias")
	}
	if _, err := manager.ResolveMode("status", ""); err == nil {
		t.Fatal("expected error for status")
	}
	if _, err := manager.ResolveMode("helm-bridge", ""); err == nil {
		t.Fatal("expected error for helm-bridge")
	}
	if _, err := manager.ResolveMode("nope", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestSecretNamespaceCache(t *testing.T) {
	t.Parallel()
	if manager.SecretNamespaceCache("") != nil || manager.SecretNamespaceCache("  , , ") != nil {
		t.Fatal("empty should be nil")
	}
	got := manager.SecretNamespaceCache("tarantool-demo, tdb-peer")
	if len(got) != 2 {
		t.Fatalf("len=%d %#v", len(got), got)
	}
}
