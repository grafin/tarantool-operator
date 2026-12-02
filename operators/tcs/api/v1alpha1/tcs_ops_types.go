package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

// TcsBackupSpec is a one-shot backup.
type TcsBackupSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
}

// TcsBackupStatus reports backup job outcome.
type TcsBackupStatus struct {
	Phase      string             `json:"phase,omitempty"`
	JobName    string             `json:"jobName,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tcsb

// TcsBackup is a one-shot backup for a TcsCluster.
type TcsBackup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TcsBackupSpec   `json:"spec,omitempty"`
	Status TcsBackupStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TcsBackupList contains a list of TcsBackup.
type TcsBackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TcsBackup `json:"items"`
}

// TcsRestoreSpec is a one-shot restore action.
type TcsRestoreSpec struct {
	commonv1.ClusterRef `json:",inline"`
	Destination         string `json:"destination"`
	S3SecretRef         string `json:"s3SecretRef"`
	Archive             string `json:"archive,omitempty"`
	Kind                string `json:"kind,omitempty"`
	IncludeWal          *bool  `json:"includeWal,omitempty"`
}

// TcsRestoreStatus reports restore job outcome.
type TcsRestoreStatus struct {
	Phase            string             `json:"phase,omitempty"`
	JobName          string             `json:"jobName,omitempty"`
	Fingerprint      string             `json:"fingerprint,omitempty"`
	CredsFingerprint string             `json:"credsFingerprint,omitempty"`
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tcsrs

// TcsRestore is a one-shot restore for a TcsCluster.
type TcsRestore struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TcsRestoreSpec   `json:"spec,omitempty"`
	Status TcsRestoreStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TcsRestoreList contains a list of TcsRestore.
type TcsRestoreList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TcsRestore `json:"items"`
}
