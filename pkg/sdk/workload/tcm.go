package workload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"tarantool-operator/pkg/sdk/cluster"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/k8scheck"
	"tarantool-operator/pkg/sdk/platform"
)

const AnnotationTCMConfigHash = platform.AnnTCMConfigHash

const recreateReasonTrustBundle = "trust-bundle"

const (
	tcmConfigVolume         = "tcm-config"
	tcmConfigKey            = "tcm.yml"
	tcmConfigPath           = "/etc/tarantooldb/tcm.yml"
	recreateReasonTCMConfig = "tcm-config"
)

// ReconcileTCM ensures TCM pods (replicaCount, default 1) + optional ClusterIP service.
func (r *Reconciler) ReconcileTCM(ctx context.Context, h *cluster.Handle) error {
	n := tcmReplicaCount(h)
	instance := ClusterInstance(h)
	wanted := map[string]struct{}{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-tcm-%d", instance, i)
		wanted[name] = struct{}{}
		if err := r.ensureTCMPod(ctx, h, instance, name, i); err != nil {
			return err
		}
	}
	if tcmEnabled(h) {
		svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: instance + "-tcm", Namespace: h.Namespace()}}
		_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
			if err := controllerutil.SetControllerReference(h.Object, svc, r.Scheme); err != nil {
				return err
			}
			svc.Labels = baseLabels(instance, RoleTCM)
			svc.Spec.Selector = baseLabels(instance, RoleTCM)
			svc.Spec.Ports = []corev1.ServicePort{{
				Name: "http", Port: DefaultTCMPort, TargetPort: intstr.FromInt32(DefaultTCMPort), Protocol: corev1.ProtocolTCP,
			}}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return r.deleteOrphansByRole(ctx, h, instance, RoleTCM, wanted)
}

func (r *Reconciler) ensureTCMPod(ctx context.Context, h *cluster.Handle, instance, name string, idx int) error {
	cfgHash, err := tcmConfigHash(h)
	if err != nil {
		return err
	}
	wantTrust, err := TrustBundleFingerprint(ctx, r.Client, h)
	if err != nil {
		return err
	}
	key := types.NamespacedName{Namespace: h.Namespace(), Name: name}
	existing := &corev1.Pod{}
	if err := r.Client.Get(ctx, key, existing); err == nil {
		if tcmPodNeedsRecreate(existing, h, cfgHash, wantTrust) {
			reason := recreateReasonTCMConfig
			if trustBundlePodNeedsRecreate(existing, wantTrust, TrustBundleAutoReload(h)) {
				reason = recreateReasonTrustBundle
			}
			return deletePodForRecreate(ctx, r.Client, existing, reason)
		}
		labels := podLabels(h, instance, RoleTCM)
		labels[LabelReplica] = fmt.Sprintf("%d", idx)
		if err := r.syncPodLabels(ctx, existing, labels); err != nil {
			return err
		}
		return r.syncPodAnnotations(ctx, existing, platformAnnotationsForRole(h, RoleTCM))
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	vols := []corev1.Volume{{
		Name: tcmConfigVolume,
		VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName: TCMConfigSecretName(h),
				Items:      []corev1.KeyToPath{{Key: tcmConfigKey, Path: tcmConfigKey}},
			},
		},
	}}
	mounts := []corev1.VolumeMount{{
		Name: tcmConfigVolume, MountPath: tcmConfigPath, SubPath: tcmConfigKey,
	}}
	var env []corev1.EnvVar
	vols, mounts, err = AppendServerTLS(ctx, r.Client, h, vols, mounts)
	if err != nil {
		return err
	}
	vols, mounts, env, err = AppendTrustBundle(ctx, r.Client, h, vols, mounts, env)
	if err != nil {
		return err
	}
	labels := podLabels(h, instance, RoleTCM)
	labels[LabelReplica] = fmt.Sprintf("%d", idx)
	pod := &corev1.Pod{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), labels),
		Spec: k8sbuild.AlwaysPodSpec([]corev1.Container{{
			Name:           "tcm",
			Image:          resolveImage(h),
			Command:        []string{"tcm"},
			Args:           []string{"-c", tcmConfigPath},
			Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: DefaultTCMPort}},
			Env:            env,
			Resources:      tcmResources(h),
			VolumeMounts:   mounts,
			ReadinessProbe: k8sbuild.TCPProbe(DefaultTCMPort, 5, 5),
		}}, vols),
	}
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	applyPodTemplateAnnotations(pod, platformAnnotationsForRole(h, RoleTCM))
	pod.Annotations[AnnotationTCMConfigHash] = cfgHash
	applyTrustBundleAnnotation(pod, wantTrust)
	applyPodExtras(&pod.Spec, "tcm", tcmExtras(h), &pod.ObjectMeta)
	applyScheduling(&pod.Spec, h, RoleTCM)
	if err := controllerutil.SetControllerReference(h.Object, pod, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.Pod(pod); err != nil {
		return err
	}
	return r.Client.Create(ctx, pod)
}

func tcmResources(h *cluster.Handle) corev1.ResourceRequirements {
	if h == nil {
		return corev1.ResourceRequirements{}
	}
	return h.Plat.TCM.Resources
}

func tcmConfigHash(h *cluster.Handle) (string, error) {
	raw, err := RenderTCMYAML(h)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16]), nil
}

func tcmPodNeedsRecreate(pod *corev1.Pod, h *cluster.Handle, cfgHash, wantTrustFP string) bool {
	if pod.Annotations == nil || pod.Annotations[AnnotationTCMConfigHash] != cfgHash {
		return true
	}
	if trustBundlePodNeedsRecreate(pod, wantTrustFP, TrustBundleAutoReload(h)) {
		return true
	}
	if podExtrasNeedRecreate(pod, tcmExtras(h)) {
		return true
	}
	if tlsEnabled(h) && !podHasVolume(pod, tlsVolumeName) {
		return true
	}
	if !podHasSecretVolume(pod, tcmConfigVolume, TCMConfigSecretName(h)) {
		return true
	}
	want := tcmResources(h)
	for i := range pod.Spec.Containers {
		if pod.Spec.Containers[i].Name == "tcm" {
			return !equality.Semantic.DeepEqual(pod.Spec.Containers[i].Resources, want)
		}
	}
	return true
}

func podHasVolume(pod *corev1.Pod, name string) bool {
	for _, v := range pod.Spec.Volumes {
		if v.Name == name {
			return true
		}
	}
	return false
}

func podHasSecretVolume(pod *corev1.Pod, volName, secretName string) bool {
	for _, v := range pod.Spec.Volumes {
		if v.Name == volName && v.Secret != nil && v.Secret.SecretName == secretName {
			return true
		}
	}
	return false
}
