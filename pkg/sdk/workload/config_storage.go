package workload

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/k8scheck"
	"tarantool-operator/pkg/sdk/topology"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// ReconcileConfigStorage ensures Tarantool config.storage pods + headless service (EE).
func (r *Reconciler) ReconcileConfigStorage(ctx context.Context, h *cluster.Handle) error {
	n := configStorageCount(h)
	if n <= 0 {
		return nil
	}
	instance := ClusterInstance(h)
	headless := instance + "-config-storage-headless"
	wanted := map[string]struct{}{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-config-storage-%d", instance, i)
		wanted[name] = struct{}{}
		labels := podLabels(h, instance, RoleConfigStorage)
		labels[LabelReplica] = fmt.Sprintf("%d", i)
		if err := r.ensureSizedPVC(ctx, h, "data-"+name,
			configStorageVolumeSize(h), configStorageStorageClass(h), labels); err != nil {
			return err
		}
		if err := r.ensureConfigStoragePod(ctx, h, instance, headless, name, i); err != nil {
			return err
		}
	}
	if err := r.ensureHeadlessService(ctx, h, headless, map[string]string{
		meta.AppNameKey:  meta.AppNameVal,
		meta.InstanceKey: instance,
		LabelRole:        RoleConfigStorage,
	}, DefaultAppPort, "iproto", false, nil); err != nil {
		return err
	}
	return r.deleteOrphansByRole(ctx, h, instance, RoleConfigStorage, wanted)
}

func (r *Reconciler) ensureConfigStoragePod(
	ctx context.Context,
	h *cluster.Handle,
	instance, headless, name string,
	idx int,
) error {
	key := types.NamespacedName{Namespace: h.Namespace(), Name: name}
	existing := &corev1.Pod{}
	if err := r.Client.Get(ctx, key, existing); err == nil {
		if existing.Spec.Hostname != name || existing.Spec.Subdomain != headless {
			if err := r.Client.Delete(ctx, existing); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
			return nil
		}
		labels := podLabels(h, instance, RoleConfigStorage)
		labels[LabelReplica] = fmt.Sprintf("%d", idx)
		if err := r.syncPodLabels(ctx, existing, labels); err != nil {
			return err
		}
		return r.syncPodAnnotations(ctx, existing, platformAnnotationsForRole(h, RoleConfigStorage))
	} else if !apierrors.IsNotFound(err) {
		return err
	}

	labels := podLabels(h, instance, RoleConfigStorage)
	labels[LabelReplica] = fmt.Sprintf("%d", idx)
	env := append([]corev1.EnvVar{}, CredentialEnv(h)...)
	env = append(env, ConfigStorageConfigEnv(h)...)
	pod := &corev1.Pod{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), labels),
		Spec: k8sbuild.AlwaysPodSpec([]corev1.Container{{
			Name:  containerNameTarantool,
			Image: resolveImage(h),
			Ports: []corev1.ContainerPort{
				{Name: portNameIproto, ContainerPort: DefaultAppPort},
				{Name: portNameMetrics, ContainerPort: DefaultMetricsPort},
			},
			Env: env,
			VolumeMounts: []corev1.VolumeMount{{
				Name: "data", MountPath: dataMountPath,
			}},
			ReadinessProbe: k8sbuild.HTTPProbe("/metrics", DefaultMetricsPort, 5, 5),
		}}, []corev1.Volume{{
			Name: "data",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data-" + name},
			},
		}}),
	}
	pod.Spec.Hostname = name
	pod.Spec.Subdomain = headless
	applyScheduling(&pod.Spec, h, RoleConfigStorage)
	applyPodTemplateAnnotations(pod, platformAnnotationsForRole(h, RoleConfigStorage))
	if err := controllerutil.SetControllerReference(h.Object, pod, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.Pod(pod); err != nil {
		return err
	}
	return r.Client.Create(ctx, pod)
}

func configStorageCount(h *cluster.Handle) int {
	if h == nil {
		return 0
	}
	return topology.ConfigStorageCount(h.Plat.Topology)
}

func configStorageVolumeSize(h *cluster.Handle) string {
	if h != nil && h.Plat.ConfigStorage.PersistenceSize != "" {
		return h.Plat.ConfigStorage.PersistenceSize
	}
	return "1Gi"
}

func configStorageStorageClass(h *cluster.Handle) string {
	if h == nil {
		return ""
	}
	return h.Plat.ConfigStorage.PersistenceSC
}
