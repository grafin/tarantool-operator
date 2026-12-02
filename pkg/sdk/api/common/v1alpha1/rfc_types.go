package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// NativeConfig is a native Tarantool 3 config fragment (YAML-equivalent JSON).
// +kubebuilder:validation:Schemaless
// +kubebuilder:validation:Type=object
// +kubebuilder:pruning:PreserveUnknownFields
type NativeConfig struct {
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	runtime.RawExtension `json:",inline"`
}

// ConfigDeliverySpec selects how instances receive configuration (TtCluster).
type ConfigDeliverySpec struct {
	// +kubebuilder:validation:Enum=file
	// file is the only CE mode; etcd/tarantool are EE via TdbCluster.configStorage.
	Type string `json:"type"`
}

// ConfigStorageSpec selects centralized config storage (TdbCluster).
type ConfigStorageSpec struct {
	File      *FileConfigStorageSpec      `json:"file,omitempty"`
	Etcd      *EtcdConfigStorageSpec      `json:"etcd,omitempty"`
	Tarantool *TarantoolConfigStorageSpec `json:"tarantool,omitempty"`
	// Integrity enables EE hash/signature publish (go-storage integrity.Codec).
	Integrity *IntegritySpec `json:"integrity,omitempty"`
}

// IntegritySpec configures EE config publish integrity (tt cluster publish parity).
type IntegritySpec struct {
	Enabled       bool   `json:"enabled,omitempty"`
	SigningSecret string `json:"signingSecret,omitempty"`
}

// FileConfigStorageSpec stores full config in a Kubernetes Secret (CE).
type FileConfigStorageSpec struct{}

// EtcdConfigStorageSpec is etcd-backed config storage (EE).
type EtcdConfigStorageSpec struct {
	Managed  *ManagedEtcdStorageSpec  `json:"managed,omitempty"`
	External *ExternalEtcdStorageSpec `json:"external,omitempty"`
}

// ManagedEtcdStorageSpec runs etcd pods managed by the operator.
type ManagedEtcdStorageSpec struct {
	Replicas    int32            `json:"replicas"`
	Persistence *EtcdPersistence `json:"persistence,omitempty"`
}

// ExternalEtcdStorageSpec uses customer etcd.
type ExternalEtcdStorageSpec struct {
	Endpoints         []string `json:"endpoints"`
	Prefix            string   `json:"prefix"`
	CredentialsSecret string   `json:"credentialsSecret,omitempty"`
	TLS               *TLSSpec `json:"tls,omitempty"`
}

// TarantoolConfigStorageSpec uses Tarantool config.storage role (EE).
type TarantoolConfigStorageSpec struct {
	Managed  *ManagedTarantoolStorageSpec  `json:"managed,omitempty"`
	External *ExternalTarantoolStorageSpec `json:"external,omitempty"`
}

// ManagedTarantoolStorageSpec runs config.storage replicas.
type ManagedTarantoolStorageSpec struct {
	Replicas    int32            `json:"replicas"`
	Persistence *EtcdPersistence `json:"persistence,omitempty"`
	Prefix      string           `json:"prefix,omitempty"`
}

// ExternalTarantoolStorageSpec uses external config.storage endpoints.
type ExternalTarantoolStorageSpec struct {
	Endpoints         []string `json:"endpoints"`
	Prefix            string   `json:"prefix"`
	CredentialsSecret string   `json:"credentialsSecret,omitempty"`
}

// GroupPersistenceSpec is per-group data/wal PVC sizing.
type GroupPersistenceSpec struct {
	Data *VolumeClaimTemplateSpec `json:"data,omitempty"`
	Wal  *VolumeClaimTemplateSpec `json:"wal,omitempty"`
}

// VolumeClaimTemplateSpec is a PVC template for a group.
type VolumeClaimTemplateSpec struct {
	Size             string `json:"size"`
	StorageClassName string `json:"storageClassName,omitempty"`
}

// ScaleDownPolicy controls shard/group removal behavior.
// +kubebuilder:validation:Enum=Drain;Forbid;Force
type ScaleDownPolicy string

const (
	ScaleDownPolicyDrain  ScaleDownPolicy = "Drain"
	ScaleDownPolicyForbid ScaleDownPolicy = "Forbid"
	ScaleDownPolicyForce  ScaleDownPolicy = "Force"
)

// PodTemplateSpec is strategic-merge patch base for workload pods (RFC §2).
type PodTemplateSpec struct {
	// +kubebuilder:pruning:PreserveUnknownFields
	corev1.PodTemplateSpec `json:",inline"`
	// VolumeClaimTemplates override PVC sizing for this group/replicaset (RFC D.3).
	VolumeClaimTemplates []corev1.PersistentVolumeClaim `json:"volumeClaimTemplates,omitempty"`
}

// ClusterRef links a resource to its parent cluster by name.
type ClusterRef struct {
	ClusterName string `json:"clusterName"`
}

// GroupReplicaStatus is per-replicaset status on TtCluster.
type GroupReplicaStatus struct {
	Name          string `json:"name,omitempty"`
	Group         string `json:"group,omitempty"`
	Replicas      int32  `json:"replicas,omitempty"`
	ReadyReplicas int32  `json:"readyReplicas,omitempty"`
}

// GroupStatus is aggregate status per config group.
type GroupStatus struct {
	Name          string `json:"name,omitempty"`
	ReadyReplicas int32  `json:"readyReplicas,omitempty"`
	Replicas      int32  `json:"replicas,omitempty"`
}
