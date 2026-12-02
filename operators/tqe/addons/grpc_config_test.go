package addons_test

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"tarantool-operator/operators/tqe/addons"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	tqeh "tarantool-operator/operators/tqe/hooks"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func mustYAMLMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T", v)
	}
	return m
}

func TestConsumerSTSCount(t *testing.T) {
	cases := []struct{ shards, cap, want int }{
		{4, 0, 4},
		{4, 2, 2},
		{5, 2, 3},
		{1, 10, 1},
	}
	for _, tc := range cases {
		if got := addons.ConsumerSTSCount(tc.shards, tc.cap); got != tc.want {
			t.Fatalf("shards=%d cap=%d got=%d want=%d", tc.shards, tc.cap, got, tc.want)
		}
	}
}

func TestRenderProducerConfig_EtcdDiscovery(t *testing.T) {
	cr := &tqev1.TqeCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "q1", Namespace: "ns"},
	}
	plat := sdktypes.PlatformSpec{
		Etcd:     sdktypes.EtcdRuntime{Prefix: "/tqe"},
		Topology: sdktypes.TopologySpec{EtcdCount: 1},
	}
	out, err := addons.RenderProducerConfig(cr, plat, &tqev1.GRPCSpec{ProducerReplicas: 1}, addons.GRPCPasswords{
		Producer: "secret-producer",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"producer:", "enabled: true", tqeh.ProducerUser,
		"config:", "etcd:", "prefix: /tqe", "q1-etcd-0",
		"pass: secret-producer",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid yaml: %v", err)
	}
	consumer := mustYAMLMap(t, parsed["consumer"])
	if consumer["enabled"] != false {
		t.Fatalf("consumer.enabled=%v", consumer["enabled"])
	}
}

func TestConsumerSTSIndex(t *testing.T) {
	idx, ok := addons.ConsumerSTSIndex("q1", "q1-tqe-api-consumer-3")
	if !ok || idx != 3 {
		t.Fatalf("got idx=%d ok=%v", idx, ok)
	}
	if _, ok := addons.ConsumerSTSIndex("q1", "q1-tqe-api-producer"); ok {
		t.Fatal("producer name should not parse as consumer index")
	}
}

func TestRenderConsumerConfig_DisabledProducer(t *testing.T) {
	cr := &tqev1.TqeCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "q1", Namespace: "ns"},
	}
	out, err := addons.RenderConsumerConfig(cr, sdktypes.PlatformSpec{}, &tqev1.GRPCSpec{}, addons.GRPCPasswords{
		Consumer: "secret-consumer",
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid yaml: %v", err)
	}
	producer := mustYAMLMap(t, parsed["producer"])
	if producer["enabled"] != false {
		t.Fatalf("producer.enabled=%v", producer["enabled"])
	}
	consumer := mustYAMLMap(t, parsed["consumer"])
	if consumer["enabled"] != true {
		t.Fatalf("consumer.enabled=%v", consumer["enabled"])
	}
	if consumer["polling_timeout"] != "500ms" {
		t.Fatalf("polling_timeout=%v", consumer["polling_timeout"])
	}
}
