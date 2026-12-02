// Package v1alpha1 is the Tarantool Column Store (TCS) API.
// +kubebuilder:object:generate=true
// +groupName=columnstore.dataplatform.vk.team
package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

const (
	Group   = "columnstore.dataplatform.vk.team"
	Version = "v1alpha1"

	LabelAppName    = "app.kubernetes.io/name"
	LabelAppNameVal = "tarantool-columnstore"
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
)

var (
	GroupVersion  = schema.GroupVersion{Group: Group, Version: Version}
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	AddToScheme   = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&TcsCluster{}, &TcsClusterList{},
		&TcsAggregator{}, &TcsAggregatorList{},
		&TcsBackup{}, &TcsBackupList{},
		&TcsRestore{}, &TcsRestoreList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}

type StorageSpec struct {
	ReplicasetCount        *int                         `json:"replicasetCount,omitempty"`
	ReplicaCount           *int                         `json:"replicaCount,omitempty"`
	Resources              corev1.ResourceRequirements  `json:"resources,omitempty"`
	Persistence            *commonv1.StoragePersistence `json:"persistence,omitempty"`
	commonv1.PlacementSpec `json:",inline"`
	commonv1.PodExtrasSpec `json:",inline"`
}

type EtcdSpec struct {
	ReplicaCount           *int                        `json:"replicaCount,omitempty"`
	Image                  *commonv1.EtcdImage         `json:"image,omitempty"`
	Persistence            *commonv1.EtcdPersistence   `json:"persistence,omitempty"`
	Resources              corev1.ResourceRequirements `json:"resources,omitempty"`
	commonv1.PlacementSpec `json:",inline"`
	commonv1.PodExtrasSpec `json:",inline"`
}

type TCMSpec struct {
	Enabled                *bool                       `json:"enabled,omitempty"`
	ReplicaCount           *int                        `json:"replicaCount,omitempty"`
	Resources              corev1.ResourceRequirements `json:"resources,omitempty"`
	commonv1.PlacementSpec `json:",inline"`
	commonv1.PodExtrasSpec `json:",inline"`
}

// SchedulerSpec is the TCS scheduler Deployment addon.
type SchedulerSpec struct {
	Enabled  *bool               `json:"enabled,omitempty"`
	Replicas int32               `json:"replicas,omitempty"`
	Image    *commonv1.ImageSpec `json:"image,omitempty"`
	Port     int32               `json:"port,omitempty"` // default 9999
}

type BackupSpec struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Schedule    string `json:"schedule,omitempty"`
	Destination string `json:"destination,omitempty"`
	S3SecretRef string `json:"s3SecretRef,omitempty"`
	Retention   int32  `json:"retention,omitempty"`
}

type RestoreSpec struct {
	Enabled     bool   `json:"enabled,omitempty"`
	Destination string `json:"destination,omitempty"`
	S3SecretRef string `json:"s3SecretRef,omitempty"`
	Archive     string `json:"archive,omitempty"`
}
