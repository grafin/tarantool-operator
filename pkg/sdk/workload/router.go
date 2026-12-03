package workload

import (
	"context"
	"fmt"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/workload/meta"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/k8scheck"
)

// ReconcileRouter ensures router pods + headless service.
// Order: replica routers first, then index-0.
func (r *Reconciler) ReconcileRouter(ctx context.Context, h *cluster.Handle) error {
	shards, rf, enabled := routerDesired(h)
	instance := ClusterInstance(h)
	wanted := map[string]struct{}{}
	if !enabled {
		if err := r.deleteOwnedService(ctx, h, instance+"-router"); err != nil {
			return err
		}
		return r.deleteOrphansByRole(ctx, h, instance, RoleRouter, wanted)
	}
	existingPods, err := r.listRolePods(ctx, h, instance, RoleRouter)
	if err != nil {
		return err
	}
	wantTrust, err := TrustBundleFingerprint(ctx, r.Client, h)
	if err != nil {
		return err
	}
	type routerID struct{ Shard, Replica int }
	var replicas, primaries []routerID
	for s := 0; s < shards; s++ {
		for rep := 0; rep < rf; rep++ {
			id := routerID{Shard: s, Replica: rep}
			wanted[fmt.Sprintf("%s-router-%d-%d", instance, s, rep)] = struct{}{}
			if rep == 0 {
				primaries = append(primaries, id)
			} else {
				replicas = append(replicas, id)
			}
		}
	}
	for _, id := range append(append([]routerID{}, replicas...), primaries...) {
		name := fmt.Sprintf("%s-router-%d-%d", instance, id.Shard, id.Replica)
		if err := r.ensureRouterPod(ctx, h, instance, name, id.Shard, id.Replica, existingPods[name], wantTrust); err != nil {
			return err
		}
	}
	svcName := instance + "-router"
	if routerHeadlessEnabled(h) {
		if err := r.ensureHeadlessService(ctx, h, svcName, map[string]string{
			meta.AppNameKey:  meta.AppNameVal,
			meta.InstanceKey: instance,
			LabelRole:        RoleRouter,
		}, DefaultAppPort, "iproto", true, routerHeadlessAnnotations(h)); err != nil {
			return err
		}
	} else if err := r.deleteOwnedService(ctx, h, svcName); err != nil {
		return err
	}
	return r.deleteOrphansByRole(ctx, h, instance, RoleRouter, wanted)
}

func (r *Reconciler) ensureRouterPod(ctx context.Context, h *cluster.Handle, instance, name string, shard, replica int, cached *corev1.Pod, wantTrust string) error {
	labels := podLabels(h, instance, RoleRouter)
	labels[LabelShard] = fmt.Sprintf("%d", shard)
	labels[LabelReplica] = fmt.Sprintf("%d", replica)
	wantFP := r.wantWorkloadsFP(h)
	wantAnns := platformAnnotationsForRole(h, RoleRouter)
	if instanceWorkloadsMatch(cached, wantFP) &&
		labelsMatch(cached.Labels, labels) &&
		annotationsSubsetMatch(cached.Annotations, wantAnns) &&
		!trustBundlePodNeedsRecreate(cached, wantTrust, TrustBundleAutoReload(h)) &&
		!podSecurityContextNeedsRecreate(cached, appPodSecurityContext(h)) {
		return nil
	}
	headless := instance + "-router"
	existing, err := r.lookupAppPod(ctx, h, name, name, headless, cached, wantTrust, appPodSecurityContext(h), r.allowPodDelete)
	if err != nil {
		return err
	}
	if existing != nil {
		wantRes := routerResources(h)
		if appPodRecreateReason(existing, h, wantTrust, name, headless, wantRes, appPodSecurityContext(h), r.DefaultInstanceManagerImage) != "" {
			return nil
		}
		if err := r.syncPodLabels(ctx, existing, labels); err != nil {
			return err
		}
		if err := r.syncPodAnnotations(ctx, existing, platformAnnotationsForRole(h, RoleRouter)); err != nil {
			return err
		}
		return r.syncInstanceWorkloadsFP(ctx, existing, wantFP)
	}
	env := make([]corev1.EnvVar, 0, 6)
	env = append(env,
		corev1.EnvVar{Name: envTTInstanceName, Value: name},
		corev1.EnvVar{Name: envTTServiceString, Value: fmt.Sprintf("%s:%d", ServiceFQDN(headless, h.Namespace()), DefaultAppPort)},
	)
	env = append(env, CredentialEnv(h)...)
	vols, mounts, err := AppendServerTLS(ctx, r.Client, h, nil, nil)
	if err != nil {
		return err
	}
	vols, mounts, env, err = AppendTrustBundle(ctx, r.Client, h, vols, mounts, env)
	if err != nil {
		return err
	}
	app := corev1.Container{
		Name:  containerNameTarantool,
		Image: resolveImage(h),
		Ports: []corev1.ContainerPort{
			{Name: portNameIproto, ContainerPort: DefaultAppPort},
			{Name: portNameMetrics, ContainerPort: DefaultMetricsPort},
		},
		Env:          env,
		Resources:    routerResources(h),
		VolumeMounts: mounts,
		// Probe metrics HTTP, not iproto TCP — TLS on :3301 makes kubelet SSL noise.
		ReadinessProbe: k8sbuild.HTTPProbe("/metrics", DefaultMetricsPort, 5, 5),
	}
	if err := applyAppContainerMutator(h, &app, RoleRouter, name); err != nil {
		return err
	}
	extras, err := mergePodExtrasMutator(h, RoleRouter, name, routerExtras(h))
	if err != nil {
		return err
	}
	pod := &corev1.Pod{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), labels),
		Spec:       k8sbuild.AlwaysPodSpec([]corev1.Container{app}, vols),
	}
	applyPodExtras(&pod.Spec, containerNameTarantool, extras, &pod.ObjectMeta)
	applyPodTemplateAnnotations(pod, platformAnnotationsForRole(h, RoleRouter))
	applyConfigRestartAnnotation(pod, h)
	applyTrustBundleAnnotation(pod, wantTrust)
	applyInstanceWorkloadsFP(pod, wantFP)
	applyScheduling(&pod.Spec, h, RoleRouter)
	pod.Spec.SecurityContext = appPodSecurityContext(h)
	pod.Spec.Hostname = name
	pod.Spec.Subdomain = headless
	applyInstanceManager(pod, r.DefaultInstanceManagerImage)
	if err := controllerutil.SetControllerReference(h.Object, pod, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.Pod(pod); err != nil {
		return err
	}
	return r.Client.Create(ctx, pod)
}
