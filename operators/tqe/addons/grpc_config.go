package addons

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	tqeh "tarantool-operator/operators/tqe/hooks"
	sdkmeta "tarantool-operator/pkg/sdk/meta"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/tt"
)

const (
	roleProducer = "grpc-producer"
	roleConsumer = "grpc-consumer"
	rolePubSub   = "grpc-pubsub"

	configMountPath = "/message-queue-ee/config.yml"
	configSubPath   = "config.yml"
	configVol       = "grpc-config"
	tlsMountPath    = "/etc/tqe-grpc-tls"

	defaultPasswordKey = "password"

	grpcHostAll         = "0.0.0.0"
	grpcPollingTimeout  = "500ms"
	needleProducerReady = `"producer-tarantool": "OK"`
	needleConsumerReady = `"consumer-tarantool": "OK"`
	needleStartedOK     = `"started": "OK"`
	grpcTLSVolume       = "grpc-tls"
	portMonitoring      = "monitoring"
)

type grpcAppConfig struct {
	AppName     string              `yaml:"app_name"`
	AppVersion  string              `yaml:"app_version"`
	CoreHost    string              `yaml:"core_host"`
	CorePort    int32               `yaml:"core_port"`
	GRPCHost    string              `yaml:"grpc_host"`
	GRPCPort    int32               `yaml:"grpc_port"`
	GRPCOptions map[string]any      `yaml:"grpc_options"`
	Log         grpcLogConfig       `yaml:"log"`
	Config      *grpcEtcdDiscovery  `yaml:"config,omitempty"`
	Producer    *grpcProducerConfig `yaml:"producer,omitempty"`
	Consumer    *grpcConsumerConfig `yaml:"consumer,omitempty"`
}

type grpcLogConfig struct {
	To string `yaml:"to"`
}

type grpcEtcdDiscovery struct {
	Etcd grpcEtcdConfig `yaml:"etcd"`
}

type grpcEtcdConfig struct {
	Endpoints            []string `yaml:"endpoints"`
	Prefix               string   `yaml:"prefix"`
	Timeout              string   `yaml:"timeout"`
	ReconnectAfter       string   `yaml:"reconnect_after"`
	MaxReconnectAttempts int      `yaml:"max_reconnect_attempts"`
}

type grpcProducerConfig struct {
	Enabled   bool               `yaml:"enabled"`
	Tarantool *grpcTarantoolAuth `yaml:"tarantool,omitempty"`
}

type grpcConsumerConfig struct {
	Enabled        bool               `yaml:"enabled"`
	PollingTimeout string             `yaml:"polling_timeout,omitempty"`
	Tarantool      *grpcTarantoolAuth `yaml:"tarantool,omitempty"`
}

type grpcTarantoolAuth struct {
	User string `yaml:"user"`
	Pass string `yaml:"pass"`
}

// GRPCPasswords holds resolved TQE gRPC account passwords.
type GRPCPasswords struct {
	Producer string
	Consumer string
}

// ConsumerSTSCount is ceil(shards/capacity); capacity≤0 → one STS per shard.
func ConsumerSTSCount(shards, capacity int) int {
	if shards <= 0 {
		shards = 1
	}
	if capacity <= 0 {
		return shards
	}
	return int(math.Ceil(float64(shards) / float64(capacity)))
}

func resolveImage(cr *tqev1.TqeCluster, grpc *tqev1.GRPCSpec) string {
	if grpc != nil && grpc.Image != nil && grpc.Image.Repository != "" {
		img := grpc.Image.Repository
		if grpc.Image.Tag != "" {
			img += ":" + grpc.Image.Tag
		}
		return img
	}
	if cr != nil && strings.TrimSpace(cr.Spec.Image.Repository) != "" {
		img := cr.Spec.Image.Repository
		if tag := strings.TrimSpace(cr.Spec.Image.Tag); tag != "" {
			img += ":" + tag
		}
		return img
	}
	return tqeh.DefaultImage
}

func etcdPrefix(_ *tqev1.TqeCluster, plat sdktypes.PlatformSpec) string {
	if plat.Etcd.Prefix != "" {
		return plat.Etcd.Prefix
	}
	return tqeh.DefaultEtcdPrefix
}

func etcdCount(plat sdktypes.PlatformSpec) int {
	if plat.Topology.EtcdCount > 0 {
		return plat.Topology.EtcdCount
	}
	return 3
}

func storageShards(plat sdktypes.PlatformSpec) int {
	if plat.Topology.StorageShards > 0 {
		return plat.Topology.StorageShards
	}
	return 1
}

func etcdDiscoveryEnabled(grpc *tqev1.GRPCSpec) bool {
	if grpc == nil || grpc.EtcdDiscovery == nil {
		return true
	}
	return *grpc.EtcdDiscovery
}

func pubsubEnabled(grpc *tqev1.GRPCSpec) bool {
	if grpc == nil || grpc.PubSub == nil {
		return false
	}
	if grpc.PubSub.Enabled != nil {
		return *grpc.PubSub.Enabled
	}
	return grpc.PubSub.Replicas > 0
}

func producerName(cr string) string { return cr + "-tqe-api-producer" }
func consumerName(cr string, i int) string {
	return fmt.Sprintf("%s-tqe-api-consumer-%d", cr, i)
}

// ConsumerSTSIndex parses the shard index from a consumer StatefulSet name.
func ConsumerSTSIndex(cr, stsName string) (int, bool) {
	prefix := cr + "-tqe-api-consumer-"
	if !strings.HasPrefix(stsName, prefix) {
		return 0, false
	}
	idx, err := strconv.Atoi(stsName[len(prefix):])
	return idx, err == nil && idx >= 0
}
func pubsubName(cr string) string { return cr + "-tqe-api-pubsub" }

func producerConfigSecretName(cr string) string { return cr + "-grpc-producer-config" }
func consumerConfigSecretName(cr string, i int) string {
	return fmt.Sprintf("%s-grpc-consumer-config-%d", cr, i)
}
func pubsubConfigSecretName(cr string) string { return cr + "-grpc-pubsub-config" }

// RenderProducerConfig builds message-queue-ee config.yml for the producer STS.
func RenderProducerConfig(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, passwords GRPCPasswords) (string, error) {
	return RenderGRPCConfig(cr, plat, grpc, roleProducer, passwords)
}

// RenderConsumerConfig builds message-queue-ee config.yml for consumer STS index.
func RenderConsumerConfig(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, passwords GRPCPasswords) (string, error) {
	return RenderGRPCConfig(cr, plat, grpc, roleConsumer, passwords)
}

// RenderPubSubConfig builds message-queue-ee config.yml for pubsub.
func RenderPubSubConfig(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, passwords GRPCPasswords) (string, error) {
	return RenderGRPCConfig(cr, plat, grpc, rolePubSub, passwords)
}

// RenderGRPCConfig marshals message-queue-ee config.yml for the given role.
func RenderGRPCConfig(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, role string, passwords GRPCPasswords) (string, error) {
	cfg := buildGRPCConfig(cr, plat, grpc, role, passwords)
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("marshal grpc config: %w", err)
	}
	return string(raw), nil
}

func buildGRPCConfig(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, role string, passwords GRPCPasswords) grpcAppConfig {
	cfg := grpcAppConfig{
		AppName:     "MESSAGE_QUEUE_EE_API",
		AppVersion:  "operator",
		CoreHost:    grpcHostAll,
		CorePort:    tqev1.GRPCMonitorPort,
		GRPCHost:    grpcHostAll,
		GRPCPort:    tqev1.GRPCPort,
		GRPCOptions: map[string]any{},
		Log:         grpcLogConfig{To: "stderr"},
	}
	if etcdDiscoveryEnabled(grpc) {
		cfg.Config = buildEtcdDiscovery(cr, plat)
	}
	switch role {
	case roleProducer:
		cfg.Consumer = &grpcConsumerConfig{Enabled: false}
		cfg.Producer = &grpcProducerConfig{
			Enabled: true,
			Tarantool: &grpcTarantoolAuth{
				User: tqeh.ProducerUser,
				Pass: passwords.Producer,
			},
		}
	case roleConsumer:
		cfg.Producer = &grpcProducerConfig{Enabled: false}
		cfg.Consumer = &grpcConsumerConfig{
			Enabled:        true,
			PollingTimeout: grpcPollingTimeout,
			Tarantool: &grpcTarantoolAuth{
				User: tqeh.ConsumerUser,
				Pass: passwords.Consumer,
			},
		}
	case rolePubSub:
		cfg.Producer = &grpcProducerConfig{
			Enabled: true,
			Tarantool: &grpcTarantoolAuth{
				User: tqeh.ProducerUser,
				Pass: passwords.Producer,
			},
		}
		cfg.Consumer = &grpcConsumerConfig{
			Enabled:        true,
			PollingTimeout: grpcPollingTimeout,
			Tarantool: &grpcTarantoolAuth{
				User: tqeh.ConsumerUser,
				Pass: passwords.Consumer,
			},
		}
	}
	return cfg
}

func buildEtcdDiscovery(cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec) *grpcEtcdDiscovery {
	inst := cr.Name
	ns := cr.Namespace
	n := etcdCount(plat)
	headless := inst + "-etcd-headless"
	endpoints := make([]string, 0, n)
	for i := 0; i < n; i++ {
		endpoints = append(endpoints, fmt.Sprintf(
			"http://%s-etcd-%d.%s.%s.svc.cluster.local:%d",
			inst, i, headless, ns, sdkmeta.DefaultEtcdPort,
		))
	}
	return &grpcEtcdDiscovery{Etcd: grpcEtcdConfig{
		Endpoints:            endpoints,
		Prefix:               etcdPrefix(cr, plat),
		Timeout:              "5s",
		ReconnectAfter:       "5s",
		MaxReconnectAttempts: 3,
	}}
}

func probeCmd(path string, needles ...string) []string {
	return tt.ShellInlineCommand(tt.GRPCHealthProbeScript(tqev1.GRPCMonitorPort, path, needles...))
}

func passwordSecretRef(cr *tqev1.TqeCluster) *corev1.SecretKeySelector {
	if cr == nil {
		return nil
	}
	sec := strings.TrimSpace(cr.Spec.CredentialsSecret)
	if sec == "" {
		return nil
	}
	return &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: sec},
		Key:                  defaultPasswordKey,
	}
}
