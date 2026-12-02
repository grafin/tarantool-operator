package addons

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	"tarantool-operator/pkg/sdk/tt"
)

func grpcSTSSpec(sts *appsv1.StatefulSet, cr *tqev1.TqeCluster, d endpointDesire) {
	reps := d.Replicas
	sts.Labels = map[string]string{
		tqev1.LabelAppName:  tqev1.LabelAppNameVal,
		tqev1.LabelInstance: cr.Name,
		tqev1.LabelRole:     d.Role,
	}
	sts.Spec.Replicas = &reps
	sts.Spec.ServiceName = d.Name
	sts.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{
		tqev1.LabelInstance: cr.Name,
		tqev1.LabelRole:     d.Role,
	}}
	sts.Spec.Template.ObjectMeta.Labels = sts.Spec.Selector.MatchLabels
}

func grpcSTSVolumesMounts(grpc *tqev1.GRPCSpec, d endpointDesire) ([]corev1.Volume, []corev1.VolumeMount) {
	vols := []corev1.Volume{{
		Name: configVol,
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName: d.ConfigSecretName,
				Items: []corev1.KeyToPath{{
					Key:  configSubPath,
					Path: configSubPath,
				}},
			},
		},
	}}
	mounts := []corev1.VolumeMount{{
		Name: configVol, MountPath: configMountPath, SubPath: configSubPath, ReadOnly: true,
	}}
	if grpc != nil && grpc.TLSSecretName != "" {
		vols = append(vols, corev1.Volume{
			Name: grpcTLSVolume,
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{SecretName: grpc.TLSSecretName},
			},
		})
		mounts = append(mounts, corev1.VolumeMount{
			Name: grpcTLSVolume, MountPath: tlsMountPath, ReadOnly: true,
		})
	}
	return vols, mounts
}

func grpcSTSInitContainers(d endpointDesire) []corev1.Container {
	script := tt.WaitIprotoPortScript(d.InitWaitHost, 3301)
	return []corev1.Container{{
		Name:    "wait-tarantool",
		Image:   d.Image,
		Command: tt.ShellInlineEvalCommand(script),
	}}
}

func grpcSTSMainContainer(grpc *tqev1.GRPCSpec, d endpointDesire, mounts []corev1.VolumeMount) corev1.Container {
	var env []corev1.EnvVar
	if grpc != nil {
		env = append(env, grpc.Env...)
	}
	return corev1.Container{
		Name:         "main",
		Image:        d.Image,
		Command:      []string{"./message-queue-ee", "-config=" + configMountPath},
		Env:          env,
		VolumeMounts: mounts,
		Ports: []corev1.ContainerPort{
			{Name: "grpc", ContainerPort: tqev1.GRPCPort},
			{Name: portMonitoring, ContainerPort: tqev1.GRPCMonitorPort},
		},
		ReadinessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{
				Command: probeCmd("/readyz", d.ReadyNeedle, needleStartedOK),
			}},
			InitialDelaySeconds: 10,
			PeriodSeconds:       10,
		},
		LivenessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{
				Command: probeCmd("/livez", d.LiveNeedle),
			}},
			InitialDelaySeconds: 30,
			PeriodSeconds:       20,
		},
	}
}
