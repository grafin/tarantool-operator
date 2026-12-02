package centralized

import (
	"testing"

	"tarantool-operator/pkg/sdk/config/delivery"
)

func TestConfigKeyAll(t *testing.T) {
	if got := ConfigKeyAll("/myapp"); got != "/myapp/config/all" {
		t.Fatalf("got %q", got)
	}
	if got := ConfigKeyAll("/myapp/"); got != "/myapp/config/all" {
		t.Fatalf("got %q", got)
	}
}

func TestNew_requiresPrefix(t *testing.T) {
	if _, err := New(Config{Mode: "etcd"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestPublish_fileModeRejected(t *testing.T) {
	c, err := New(Config{Prefix: "/app", Mode: "file"})
	if err != nil {
		t.Fatal(err)
	}
	pub := &Publisher{Client: c}
	if err := pub.Publish(t.Context(), delivery.Document{YAML: []byte("x")}); err == nil {
		t.Fatal("expected error")
	}
}

func TestNewFromConfig(t *testing.T) {
	c, err := NewFromConfig(Config{Prefix: "/app", Mode: "etcd", Endpoints: []string{"http://127.0.0.1:2379"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode() != "etcd" || c.Prefix() != "/app" {
		t.Fatalf("mode=%q prefix=%q", c.Mode(), c.Prefix())
	}
}
