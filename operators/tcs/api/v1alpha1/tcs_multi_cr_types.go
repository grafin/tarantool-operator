package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TcsClusterSpec is TCS cluster-wide settings (thin product layer over TtCluster).
type TcsClusterSpec struct {
	Image             commonv1.ImageSpec           `json:"image"`
	CredentialsSecret string                       `json:"credentialsSecret,omitempty"`
	ConfigStorage     commonv1.ConfigStorageSpec   `json:"configStorage"`
	Config            *commonv1.NativeConfig       `json:"config,omitempty"`
	TLS               *commonv1.TLSSpec            `json:"tls,omitempty"`
	TrustBundle       *corev1.LocalObjectReference `json:"trustBundle,omitempty"`
	// JobsImage overrides the tt/curl/kubectl image used for bootstrap/discover/publish Jobs.
	JobsImage string `json:"jobsImage,omitempty"`
	// Command overrides storage container command (default /tarantool_column_store/tarantool).
	Command string `json:"command,omitempty"`
	// AggregatorSchema is roles_cfg for app/aggregator_role (JSON object).
	AggregatorSchema *runtime.RawExtension `json:"aggregatorSchema,omitempty"`
	// ManualLeaders maps group/replicaset → instance for manual failover.
	ManualLeaders map[string]string `json:"manualLeaders,omitempty"`
	// Scheduler is the product addon (Deployment :9999).
	Scheduler *SchedulerSpec `json:"scheduler,omitempty"`
	// Backup configures full (box.backup) scheduled backup (mapped to OpsDesire).
	Backup *BackupSpec `json:"backup,omitempty"`
}

// TcsClusterStatus mirrors aggregate readiness for column store users.
type TcsClusterStatus struct {
	Phase                    string                 `json:"phase,omitempty"`
	Ready                    bool                   `json:"ready,omitempty"`
	ConfigPublishFingerprint string                 `json:"configPublishFingerprint,omitempty"`
	Groups                   []commonv1.GroupStatus `json:"groups,omitempty"`
	Conditions               []metav1.Condition     `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tcsc
// +kubebuilder:printcolumn:name="Ready",type=boolean,JSONPath=`.status.ready`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TcsCluster is the Tarantool Column Store cluster resource (product layer over TtCluster).
type TcsCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TcsClusterSpec   `json:"spec,omitempty"`
	Status TcsClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TcsClusterList contains a list of TcsCluster.
type TcsClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TcsCluster `json:"items"`
}

// TcsAggregatorSpec is the aggregator storage group for TCS.
type TcsAggregatorSpec struct {
	commonv1.ClusterRef          `json:",inline"`
	commonv1.StorageTopology     `json:",inline"`
	commonv1.StorageGroupOverlay `json:",inline"`
}

// TcsAggregatorStatus reports aggregator group readiness.
type TcsAggregatorStatus struct {
	commonv1.StorageGroupStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicasets,statuspath=.status.replicasets
// +kubebuilder:resource:shortName=tcsa
// +kubebuilder:printcolumn:name="Cluster",type=string,JSONPath=`.spec.clusterName`
// +kubebuilder:printcolumn:name="Replicasets",type=integer,JSONPath=`.spec.replicasets`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TcsAggregator is the aggregator group in a TcsCluster.
type TcsAggregator struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TcsAggregatorSpec   `json:"spec,omitempty"`
	Status TcsAggregatorStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TcsAggregatorList contains a list of TcsAggregator.
type TcsAggregatorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TcsAggregator `json:"items"`
}
