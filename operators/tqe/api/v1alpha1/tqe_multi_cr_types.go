package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TqeClusterSpec is TQE cluster-wide settings (thin product layer over TtCluster).
type TqeClusterSpec struct {
	Image             commonv1.ImageSpec           `json:"image"`
	CredentialsSecret string                       `json:"credentialsSecret,omitempty"`
	ConfigStorage     commonv1.ConfigStorageSpec   `json:"configStorage"`
	Config            *commonv1.NativeConfig       `json:"config,omitempty"`
	TLS               *commonv1.TLSSpec            `json:"tls,omitempty"`
	TrustBundle       *corev1.LocalObjectReference `json:"trustBundle,omitempty"`
	// JobsImage overrides the tt/curl/kubectl image used for bootstrap/discover/publish Jobs.
	JobsImage string `json:"jobsImage,omitempty"`
	// Queues feeds roles.tqe-storage roles_cfg (product-specific).
	Queues []QueueSpec `json:"queues,omitempty"`
	// GRPC configures producer/consumer/pubsub StatefulSet addons.
	GRPC *GRPCSpec `json:"grpc,omitempty"`
	// Backup configures full (box.backup) scheduled backup (mapped to OpsDesire).
	Backup *BackupSpec `json:"backup,omitempty"`
}

// TqeClusterStatus mirrors aggregate readiness for queue users.
type TqeClusterStatus struct {
	Phase                    string                 `json:"phase,omitempty"`
	Ready                    bool                   `json:"ready,omitempty"`
	ConfigPublishFingerprint string                 `json:"configPublishFingerprint,omitempty"`
	Groups                   []commonv1.GroupStatus `json:"groups,omitempty"`
	Conditions               []metav1.Condition     `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tqec
// +kubebuilder:printcolumn:name="Ready",type=boolean,JSONPath=`.status.ready`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TqeCluster is the Tarantool Queue cluster resource (product layer over TtCluster).
type TqeCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TqeClusterSpec   `json:"spec,omitempty"`
	Status TqeClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TqeClusterList contains a list of TqeCluster.
type TqeClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TqeCluster `json:"items"`
}

// TqeStorageSpec is one storage group for TQE.
type TqeStorageSpec struct {
	commonv1.ClusterRef          `json:",inline"`
	commonv1.StorageTopology     `json:",inline"`
	commonv1.StorageGroupOverlay `json:",inline"`
}

// TqeStorageStatus reports group readiness.
type TqeStorageStatus struct {
	commonv1.StorageGroupStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicasets,statuspath=.status.replicasets
// +kubebuilder:resource:shortName=tqes
// +kubebuilder:printcolumn:name="Cluster",type=string,JSONPath=`.spec.clusterName`
// +kubebuilder:printcolumn:name="Replicasets",type=integer,JSONPath=`.spec.replicasets`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TqeStorage is one storage group in a TqeCluster.
type TqeStorage struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TqeStorageSpec   `json:"spec,omitempty"`
	Status TqeStorageStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TqeStorageList contains a list of TqeStorage.
type TqeStorageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TqeStorage `json:"items"`
}

// TqeRoutersSpec is one router group for TQE.
type TqeRoutersSpec struct {
	commonv1.ClusterRef       `json:",inline"`
	commonv1.RoleTopology     `json:",inline"`
	commonv1.RoleGroupOverlay `json:",inline"`
}

// TqeRoutersStatus reports router group readiness.
type TqeRoutersStatus struct {
	commonv1.RoleGroupStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicas,statuspath=.status.replicas
// +kubebuilder:resource:shortName=tqer
// +kubebuilder:printcolumn:name="Cluster",type=string,JSONPath=`.spec.clusterName`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TqeRouters is one router group in a TqeCluster.
type TqeRouters struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TqeRoutersSpec   `json:"spec,omitempty"`
	Status TqeRoutersStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TqeRoutersList contains a list of TqeRouters.
type TqeRoutersList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TqeRouters `json:"items"`
}
