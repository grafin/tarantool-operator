package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TdbClusterSpec is TarantoolDB cluster-wide settings (RFC product layer).
type TdbClusterSpec struct {
	Image             commonv1.ImageSpec           `json:"image"`
	CredentialsSecret string                       `json:"credentialsSecret,omitempty"`
	Credentials       *commonv1.CredentialsSpec    `json:"credentials,omitempty"`
	ConfigStorage     commonv1.ConfigStorageSpec   `json:"configStorage"`
	Config            *commonv1.NativeConfig       `json:"config,omitempty"`
	TLS               *commonv1.TLSSpec            `json:"tls,omitempty"`
	TrustBundle       *corev1.LocalObjectReference `json:"trustBundle,omitempty"`
	// Spaces desired state (Phase 4). Applied via Job when fingerprint changes.
	Spaces []SpaceSpec `json:"spaces,omitempty"`
	// ExternalReplication describes optional async replication targets (Phase 4).
	ExternalReplication *ExternalReplicationSpec `json:"externalReplication,omitempty"`
	// JobsImage overrides the tt/curl/kubectl image used for backup/restore/spaces Jobs.
	JobsImage string `json:"jobsImage,omitempty"`
	// Backup configures full (box.backup) scheduled backup (mapped to OpsDesire).
	Backup *BackupSpec `json:"backup,omitempty"`
}

// BackupSpec is full-only backup intent (mapped to OpsDesire via adapt).
type BackupSpec struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Schedule    string `json:"schedule,omitempty"`
	Destination string `json:"destination,omitempty"`
	S3SecretRef string `json:"s3SecretRef,omitempty"`
	Retention   int32  `json:"retention,omitempty"`
}

// TdbClusterStatus mirrors TtCluster aggregate view for product users.
type TdbClusterStatus struct {
	Phase                    string                        `json:"phase,omitempty"`
	Ready                    bool                          `json:"ready,omitempty"`
	ConfigPublishFingerprint string                        `json:"configPublishFingerprint,omitempty"`
	Groups                   []commonv1.GroupStatus        `json:"groups,omitempty"`
	Replicasets              []commonv1.GroupReplicaStatus `json:"replicasets,omitempty"`
	// SpacesFingerprint is hash/fingerprint of applied spaces.
	SpacesFingerprint string `json:"spacesFingerprint,omitempty"`
	// ExternalReplicationReady reports whether endpoints are configured.
	ExternalReplicationReady bool               `json:"externalReplicationReady,omitempty"`
	Conditions               []metav1.Condition `json:"conditions,omitempty"`
	// Failure mirrors the TtCluster failure: reason, message, fix and the object at fault.
	Failure *commonv1.FailureStatus `json:"failure,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tdbc
// +kubebuilder:printcolumn:name="Ready",type=boolean,JSONPath=`.status.ready`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TdbCluster is the TarantoolDB cluster resource (product layer over TtCluster).
type TdbCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TdbClusterSpec   `json:"spec,omitempty"`
	Status TdbClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TdbClusterList contains a list of TdbCluster.
type TdbClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TdbCluster `json:"items"`
}

// TdbStorageSpec is one storage group (name = groups.<name> in config).
type TdbStorageSpec struct {
	commonv1.ClusterRef          `json:",inline"`
	commonv1.StorageTopology     `json:",inline"`
	commonv1.StorageGroupOverlay `json:",inline"`
}

// TdbStorageStatus reports group readiness.
type TdbStorageStatus struct {
	commonv1.StorageGroupStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicasets,statuspath=.status.replicasets
// +kubebuilder:resource:shortName=tdbs
// +kubebuilder:printcolumn:name="Cluster",type=string,JSONPath=`.spec.clusterName`
// +kubebuilder:printcolumn:name="Replicasets",type=integer,JSONPath=`.spec.replicasets`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TdbStorage is one storage group in a TdbCluster.
type TdbStorage struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TdbStorageSpec   `json:"spec,omitempty"`
	Status TdbStorageStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TdbStorageList contains a list of TdbStorage.
type TdbStorageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TdbStorage `json:"items"`
}

// TdbRoutersSpec is one router group.
type TdbRoutersSpec struct {
	commonv1.ClusterRef       `json:",inline"`
	commonv1.RoleTopology     `json:",inline"`
	commonv1.RoleGroupOverlay `json:",inline"`
}

// TdbRoutersStatus reports router group readiness.
type TdbRoutersStatus struct {
	commonv1.RoleGroupStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:subresource:scale:specpath=.spec.replicas,statuspath=.status.replicas
// +kubebuilder:resource:shortName=tdbr
// +kubebuilder:printcolumn:name="Cluster",type=string,JSONPath=`.spec.clusterName`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TdbRouters is one router group in a TdbCluster.
type TdbRouters struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TdbRoutersSpec   `json:"spec,omitempty"`
	Status TdbRoutersStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TdbRoutersList contains a list of TdbRouters.
type TdbRoutersList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TdbRouters `json:"items"`
}

// TdbBackupSpec is a one-shot backup.
type TdbBackupSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
}

// TdbBackupStatus reports backup job outcome.
type TdbBackupStatus struct {
	Phase      string             `json:"phase,omitempty"`
	JobName    string             `json:"jobName,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tdbb

// TdbBackup is a one-shot backup for a TdbCluster.
type TdbBackup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TdbBackupSpec   `json:"spec,omitempty"`
	Status TdbBackupStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TdbBackupList contains a list of TdbBackup.
type TdbBackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TdbBackup `json:"items"`
}

// TdbRestoreSpec is a one-shot restore action.
type TdbRestoreSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
	Archive             string `json:"archive,omitempty"`
	Kind                string `json:"kind,omitempty"`
	IncludeWal          *bool  `json:"includeWal,omitempty"`
}

// TdbRestoreStatus reports restore job outcome (not desired state on cluster).
type TdbRestoreStatus struct {
	Phase            string             `json:"phase,omitempty"`
	JobName          string             `json:"jobName,omitempty"`
	Fingerprint      string             `json:"fingerprint,omitempty"`
	CredsFingerprint string             `json:"credsFingerprint,omitempty"`
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tdbrs

// TdbRestore is a one-shot restore for a TdbCluster.
type TdbRestore struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TdbRestoreSpec   `json:"spec,omitempty"`
	Status TdbRestoreStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TdbRestoreList contains a list of TdbRestore.
type TdbRestoreList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TdbRestore `json:"items"`
}

func init() {
	SchemeBuilder.Register(
		&TdbCluster{}, &TdbClusterList{},
		&TdbStorage{}, &TdbStorageList{},
		&TdbRouters{}, &TdbRoutersList{},
		&TdbBackup{}, &TdbBackupList{},
		&TdbRestore{}, &TdbRestoreList{},
	)
}
