package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TqeBackupSpec is a one-shot backup.
type TqeBackupSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
}

// TqeBackupStatus reports backup job outcome.
type TqeBackupStatus struct {
	Phase      string             `json:"phase,omitempty"`
	JobName    string             `json:"jobName,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tqeb

// TqeBackup is a one-shot backup for a TqeCluster.
type TqeBackup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TqeBackupSpec   `json:"spec,omitempty"`
	Status TqeBackupStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TqeBackupList contains a list of TqeBackup.
type TqeBackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TqeBackup `json:"items"`
}

// TqeRestoreSpec is a one-shot restore action.
type TqeRestoreSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
	Archive             string `json:"archive,omitempty"`
	Kind                string `json:"kind,omitempty"`
	IncludeWal          *bool  `json:"includeWal,omitempty"`
}

// TqeRestoreStatus reports restore job outcome.
type TqeRestoreStatus struct {
	Phase            string             `json:"phase,omitempty"`
	JobName          string             `json:"jobName,omitempty"`
	Fingerprint      string             `json:"fingerprint,omitempty"`
	CredsFingerprint string             `json:"credsFingerprint,omitempty"`
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tqers

// TqeRestore is a one-shot restore for a TqeCluster.
type TqeRestore struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TqeRestoreSpec   `json:"spec,omitempty"`
	Status TqeRestoreStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TqeRestoreList contains a list of TqeRestore.
type TqeRestoreList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TqeRestore `json:"items"`
}
