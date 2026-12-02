package adapt

import (
	corev1 "k8s.io/api/core/v1"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// PodExtras maps CR PodExtrasSpec into SDK PodExtras.
func PodExtras(in commonv1.PodExtrasSpec) sdktypes.PodExtras {
	return sdktypes.PodExtras{
		InitContainers: append([]corev1.Container(nil), in.InitContainers...),
		Containers:     append([]corev1.Container(nil), in.Containers...),
		Volumes:        append([]corev1.Volume(nil), in.Volumes...),
		VolumeMounts:   append([]corev1.VolumeMount(nil), in.VolumeMounts...),
		Env:            append([]corev1.EnvVar(nil), in.Env...),
	}
}

// PodExtrasFields maps promoted PodExtrasSpec fields into SDK PodExtras.
func PodExtrasFields(init, containers []corev1.Container, vols []corev1.Volume, mounts []corev1.VolumeMount, env []corev1.EnvVar) sdktypes.PodExtras {
	return PodExtras(commonv1.PodExtrasSpec{
		InitContainers: init,
		Containers:     containers,
		Volumes:        vols,
		VolumeMounts:   mounts,
		Env:            env,
	})
}
