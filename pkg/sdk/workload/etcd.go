package workload

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"tarantool-operator/pkg/sdk/cluster"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/k8scheck"
	"tarantool-operator/pkg/sdk/workload/meta"
)

const etcdDataDir = "/bitnami/etcd/data"

// ReconcileEtcd ensures etcd pods + headless service (odd count).
func (r *Reconciler) ReconcileEtcd(ctx context.Context, h *cluster.Handle) error {
	n := etcdCount(h)
	instance := ClusterInstance(h)
	if n <= 0 {
		return r.deleteOrphansByRole(ctx, h, instance, RoleEtcd, map[string]struct{}{})
	}
	wanted := map[string]struct{}{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-etcd-%d", instance, i)
		wanted[name] = struct{}{}
		if err := r.ensureSizedPVC(ctx, h, "data-"+name, etcdVolumeSize(h), etcdStorageClass(h), podLabels(h, instance, RoleEtcd)); err != nil {
			return err
		}
		if err := r.ensureEtcdPod(ctx, h, instance, name, i, n); err != nil {
			return err
		}
	}
	svc := instance + "-etcd-headless"
	if err := r.ensureHeadlessService(ctx, h, svc, map[string]string{
		meta.AppNameKey:  meta.AppNameVal,
		meta.InstanceKey: instance,
		LabelRole:        RoleEtcd,
	}, DefaultEtcdPort, "client", false, nil); err != nil {
		return err
	}
	return r.deleteOrphansByRole(ctx, h, instance, RoleEtcd, wanted)
}

func (r *Reconciler) ensureEtcdPod(ctx context.Context, h *cluster.Handle, instance, name string, idx, total int) error {
	headless := instance + "-etcd-headless"
	key := types.NamespacedName{Namespace: h.Namespace(), Name: name}
	existing := &corev1.Pod{}
	err := r.Client.Get(ctx, key, existing)
	if err == nil {
		return r.syncExistingEtcdPod(ctx, h, instance, name, headless, idx, existing)
	}
	if !apierrors.IsNotFound(err) {
		return err
	}

	initial := make([]string, 0, total)
	for i := 0; i < total; i++ {
		peerName := fmt.Sprintf("%s-etcd-%d", instance, i)
		peer := fmt.Sprintf("%s=http://%s:2380", peerName, PodServiceFQDN(peerName, headless, h.Namespace()))
		initial = append(initial, peer)
	}

	labels := podLabels(h, instance, RoleEtcd)
	labels[LabelReplica] = fmt.Sprintf("%d", idx)
	advertise := PodServiceFQDN(name, headless, h.Namespace())
	pod := &corev1.Pod{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), labels),
		Spec: k8sbuild.AlwaysPodSpec([]corev1.Container{{
			Name:  "etcd",
			Image: resolveEtcdImage(h),
			Ports: []corev1.ContainerPort{
				{Name: "client", ContainerPort: DefaultEtcdPort},
				{Name: "peer", ContainerPort: 2380},
			},
			Env: []corev1.EnvVar{
				{Name: "ALLOW_NONE_AUTHENTICATION", Value: "yes"},
				{Name: "ETCD_NAME", Value: name},
				{Name: "ETCD_DATA_DIR", Value: etcdDataDir},
				{Name: "ETCD_INITIAL_CLUSTER", Value: strings.Join(initial, ",")},
				{Name: "ETCD_INITIAL_CLUSTER_STATE", Value: "new"},
				{Name: "ETCD_LISTEN_CLIENT_URLS", Value: "http://" + net.JoinHostPort("0.0.0.0", strconv.FormatInt(int64(DefaultEtcdPort), 10))},
				{Name: "ETCD_ADVERTISE_CLIENT_URLS", Value: "http://" + net.JoinHostPort(advertise, strconv.FormatInt(int64(DefaultEtcdPort), 10))},
				{Name: "ETCD_LISTEN_PEER_URLS", Value: "http://0.0.0.0:2380"},
				{Name: "ETCD_INITIAL_ADVERTISE_PEER_URLS", Value: "http://" + net.JoinHostPort(advertise, "2380")},
			},
			Resources:      etcdResources(h),
			VolumeMounts:   []corev1.VolumeMount{{Name: "data", MountPath: "/bitnami/etcd/data"}},
			ReadinessProbe: k8sbuild.TCPProbe(DefaultEtcdPort, 5, 5),
		}}, []corev1.Volume{{
			Name: "data",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data-" + name},
			},
		}}),
	}
	// Headless A-records: {pod}.{subdomain}.{ns}.svc — required for peer/client DNS used above.
	pod.Spec.Hostname = name
	pod.Spec.Subdomain = headless
	applyScheduling(&pod.Spec, h, RoleEtcd)
	pod.Spec.SecurityContext = etcdPodSecurityContext(h)
	applyPodTemplateAnnotations(pod, platformAnnotationsForRole(h, RoleEtcd))
	applyPodExtras(&pod.Spec, "etcd", etcdExtras(h), &pod.ObjectMeta)
	if err := controllerutil.SetControllerReference(h.Object, pod, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.Pod(pod); err != nil {
		return err
	}
	return r.Client.Create(ctx, pod)
}

func (r *Reconciler) syncExistingEtcdPod(
	ctx context.Context,
	h *cluster.Handle,
	instance, name, headless string,
	idx int,
	existing *corev1.Pod,
) error {
	// Hostname/Subdomain are immutable; recreate if missing so member FQDN exists.
	if existing.Spec.Hostname != name || existing.Spec.Subdomain != headless {
		if err := r.Client.Delete(ctx, existing); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		return nil
	}
	if containerResourcesNeedRecreate(existing, "etcd", etcdResources(h)) {
		return deletePodForRecreate(ctx, r.Client, existing, "resources")
	}
	if podExtrasNeedRecreate(existing, etcdExtras(h)) {
		return deletePodForRecreate(ctx, r.Client, existing, "pod-extras")
	}
	if podSecurityContextNeedsRecreate(existing, etcdPodSecurityContext(h)) {
		return deletePodForRecreate(ctx, r.Client, existing, recreateReasonPodSecurityContext)
	}
	labels := podLabels(h, instance, RoleEtcd)
	labels[LabelReplica] = fmt.Sprintf("%d", idx)
	if err := r.syncPodLabels(ctx, existing, labels); err != nil {
		return err
	}
	return r.syncPodAnnotations(ctx, existing, platformAnnotationsForRole(h, RoleEtcd))
}
