// Package v1alpha1 is the Tarantool Queue Enterprise (TQE) API.
// +kubebuilder:object:generate=true
// +groupName=queue.dataplatform.vk.team
package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

const (
	Group   = "queue.dataplatform.vk.team"
	Version = "v1alpha1"

	LabelAppName    = "app.kubernetes.io/name"
	LabelAppNameVal = "tarantool-queue"
	LabelInstance   = "app.kubernetes.io/instance"
	LabelPartOf     = "data.vkcs.cloud/part-of"
	LabelRole       = Group + "/role"
	LabelShard      = Group + "/shard"
	LabelReplica    = Group + "/replica"

	ConditionReady       = "Ready"
	ConditionProgressing = "Progressing"
	ConditionDegraded    = "Degraded"

	PhasePending     = "Pending"
	PhaseProgressing = "Progressing"
	PhaseRunning     = "Running"
	PhaseFailed      = "Failed"

	GRPCPort        = int32(18182)
	GRPCMonitorPort = int32(18184)
)

var (
	GroupVersion  = schema.GroupVersion{Group: Group, Version: Version}
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	AddToScheme   = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&TqeCluster{}, &TqeClusterList{},
		&TqeStorage{}, &TqeStorageList{},
		&TqeRouters{}, &TqeRoutersList{},
		&TqeBackup{}, &TqeBackupList{},
		&TqeRestore{}, &TqeRestoreList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}

// QueueSpec is one queue in roles_cfg.roles.tqe-storage.queues.
type QueueSpec struct {
	Name              string `json:"name"`
	DeduplicationMode string `json:"deduplicationMode,omitempty"`
}

// GRPCSpec is the product addon surface (Producer / Consumer / PubSub STS).
type GRPCSpec struct {
	// ProducerReplicas for the gRPC producer StatefulSet (0 = disabled).
	ProducerReplicas int32 `json:"producerReplicas,omitempty"`
	// ConsumerReplicas is replicas *inside* each consumer StatefulSet (chart consumer.replicas).
	ConsumerReplicas int32 `json:"consumerReplicas,omitempty"`
	// ConsumerCapacity is shards per consumer STS; 0 → one STS per shard (chart nil capacity).
	ConsumerCapacity int32 `json:"consumerCapacity,omitempty"`
	// PubSub enables the hybrid producer+consumer pubsub STS (chart pubsub).
	PubSub *PubSubSpec `json:"pubsub,omitempty"`
	// TLSSecretName mounts gRPC TLS material at /etc/tqe-grpc-tls.
	TLSSecretName string `json:"tlsSecretName,omitempty"`
	// EtcdDiscovery when true/nil uses etcd for tarantool connections (chart default path).
	EtcdDiscovery *bool               `json:"etcdDiscovery,omitempty"`
	Image         *commonv1.ImageSpec `json:"image,omitempty"`
	Env           []corev1.EnvVar     `json:"env,omitempty"`
}

// PubSubSpec configures the pubsub gRPC StatefulSet.
type PubSubSpec struct {
	Enabled  *bool `json:"enabled,omitempty"`
	Replicas int32 `json:"replicas,omitempty"`
}

// BackupSpec is full-only backup intent (mapped to OpsDesire).
type BackupSpec struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Schedule    string `json:"schedule,omitempty"`
	Destination string `json:"destination,omitempty"`
	S3SecretRef string `json:"s3SecretRef,omitempty"`
	Retention   int32  `json:"retention,omitempty"`
}

// RestoreSpec is one-shot restore intent.
type RestoreSpec struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Destination string `json:"destination,omitempty"`
	S3SecretRef string `json:"s3SecretRef,omitempty"`
	Archive     string `json:"archive,omitempty"`
}
