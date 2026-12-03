package workload

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/workload/meta"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/k8sbuild"
	"tarantool-operator/pkg/sdk/k8scheck"
)

type storageID struct {
	Shard   int
	Replica int
}

func (id storageID) Name(h string) string {
	return fmt.Sprintf("%s-storage-%d-%d", h, id.Shard, id.Replica)
}

func (id storageID) DataPVC(h string) string {
	return fmt.Sprintf("data-%s", id.Name(h))
}

func (id storageID) WalPVC(h string) string {
	return fmt.Sprintf("wal-%s", id.Name(h))
}

func (id storageID) ServiceName(h string) string {
	return fmt.Sprintf("%s-storage-%d", h, id.Shard)
}

// ReconcileStorage ensures storage Pods/PVCs/Services.
// Within each shard: replicas first, then primary. Shards run concurrently (ShardParallelism).
func (r *Reconciler) ReconcileStorage(ctx context.Context, h *cluster.Handle) error {
	shards, rf := storageDesired(h)
	instance := ClusterInstance(h)
	wanted := map[string]struct{}{}

	existingPods, err := r.listRolePods(ctx, h, instance, RoleStorage)
	if err != nil {
		return err
	}
	wantTrust, err := TrustBundleFingerprint(ctx, r.Client, h)
	if err != nil {
		return err
	}

	type shardWork struct {
		replicas  []storageID
		primaries []storageID
	}
	works := make([]shardWork, shards)
	for s := 0; s < shards; s++ {
		for rep := 0; rep < rf; rep++ {
			id := storageID{Shard: s, Replica: rep}
			wanted[id.Name(instance)] = struct{}{}
			if rep == 0 {
				works[s].primaries = append(works[s].primaries, id)
			} else {
				works[s].replicas = append(works[s].replicas, id)
			}
		}
	}

	par := shardParallelism(r)
	sem := make(chan struct{}, par)
	errCh := make(chan error, shards)
	var wg sync.WaitGroup
	for shardIdx := 0; shardIdx < shards; shardIdx++ {
		work := works[shardIdx]
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := r.ensureStorageShard(ctx, h, instance, work, existingPods, wantTrust); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return r.deleteOrphansByRole(ctx, h, instance, RoleStorage, wanted)
}

func (r *Reconciler) ensureStorageShard(
	ctx context.Context,
	h *cluster.Handle,
	instance string,
	work struct {
		replicas  []storageID
		primaries []storageID
	},
	existingPods map[string]*corev1.Pod,
	wantTrust string,
) error {
	ids := append(append([]storageID{}, work.replicas...), work.primaries...)
	seenSvc := map[string]struct{}{}
	for _, id := range ids {
		cached := existingPods[id.Name(instance)]
		if err := r.ensureSizedPVC(ctx, h, id.DataPVC(instance), storageVolumeSize(h), storageStorageClass(h), storageLabels(h, instance, id)); err != nil {
			return err
		}
		if walEnabled(h) {
			if err := r.ensureSizedPVC(ctx, h, id.WalPVC(instance), walVolumeSize(h), walStorageClass(h), storageLabels(h, instance, id)); err != nil {
				return err
			}
		}
		if err := r.ensureStoragePod(ctx, h, instance, id, cached, wantTrust); err != nil {
			return err
		}
		svc := id.ServiceName(instance)
		if _, ok := seenSvc[svc]; ok {
			continue
		}
		seenSvc[svc] = struct{}{}
		if !storageHeadlessEnabled(h) {
			if err := r.deleteOwnedService(ctx, h, svc); err != nil {
				return err
			}
			continue
		}
		if err := r.ensureHeadlessService(ctx, h, svc, map[string]string{
			meta.AppNameKey:  meta.AppNameVal,
			meta.InstanceKey: instance,
			LabelRole:        RoleStorage,
			LabelShard:       fmt.Sprintf("%d", id.Shard),
		}, DefaultAppPort, "iproto", true, storageHeadlessAnnotations(h)); err != nil {
			return err
		}
	}
	return nil
}

func storageLabels(h *cluster.Handle, instance string, id storageID) map[string]string {
	l := podLabels(h, instance, RoleStorage)
	applyStorageShardTemplateLabels(l, h, id.Shard)
	l[LabelShard] = fmt.Sprintf("%d", id.Shard)
	l[LabelReplica] = fmt.Sprintf("%d", id.Replica)
	l[meta.LabelVShardRole] = DesignatedRoleLabel(id.Replica)
	return l
}

// applyStorageShardTemplateLabels merges spec.tarantool.storage.shardTemplateLabels[<shard>]
// onto labels (same keys override). Key semantics are chart-defined.
func applyStorageShardTemplateLabels(labels map[string]string, h *cluster.Handle, shard int) {
	if h == nil || len(h.Plat.Storage.ShardTemplateLabels) == 0 {
		return
	}
	for k, v := range h.Plat.Storage.ShardTemplateLabels[fmt.Sprintf("%d", shard)] {
		if k == "" {
			continue
		}
		labels[k] = v
	}
}

// DesignatedRoleLabel returns the vshard role label for a storage replica index.
func DesignatedRoleLabel(replicaIdx int) string {
	if replicaIdx == 0 {
		return meta.VShardRolePrimary
	}
	return meta.VShardRoleReplica
}

func labelsMatch(have, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

func annotationsSubsetMatch(have, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

func (r *Reconciler) ensureStoragePod(ctx context.Context, h *cluster.Handle, instance string, id storageID, cached *corev1.Pod, wantTrust string) error {
	name := id.Name(instance)
	wantFP := r.wantWorkloadsFP(h)
	wantLabels := storageLabels(h, instance, id)
	wantAnns := storageAnnotations(h, id.Shard)
	if cached != nil {
		if obs := cached.Annotations[meta.AnnotationObservedRole]; obs != "" {
			wantLabels[meta.LabelVShardRole] = obs
		}
	}
	// Already stamped + labels/anns OK + trust OK → skip lookup/create.
	if instanceWorkloadsMatch(cached, wantFP) &&
		labelsMatch(cached.Labels, wantLabels) &&
		annotationsSubsetMatch(cached.Annotations, wantAnns) &&
		!trustBundlePodNeedsRecreate(cached, wantTrust, TrustBundleAutoReload(h)) &&
		!podSecurityContextNeedsRecreate(cached, appPodSecurityContext(h)) {
		return nil
	}
	existing, err := r.lookupAppPod(ctx, h, name, name, id.ServiceName(instance), cached, wantTrust, appPodSecurityContext(h), r.allowPodDelete)
	if err != nil {
		return err
	}
	if existing != nil {
		return r.syncExistingStoragePod(ctx, h, instance, id, existing, wantFP, wantTrust)
	}
	return r.createStoragePod(ctx, h, instance, id, wantFP, wantTrust)
}

func (r *Reconciler) syncExistingStoragePod(
	ctx context.Context,
	h *cluster.Handle,
	instance string,
	id storageID,
	existing *corev1.Pod,
	wantFP, wantTrust string,
) error {
	wantRes := storageResources(h)
	name := existing.Name
	if appPodRecreateReason(existing, h, wantTrust, name, id.ServiceName(instance), wantRes, appPodSecurityContext(h), r.DefaultInstanceManagerImage) != "" {
		// Recreate deferred by budget — do not stamp the new fingerprint on the stale pod.
		return nil
	}
	syncLabels := storageLabels(h, instance, id)
	if obs := existing.Annotations[meta.AnnotationObservedRole]; obs != "" {
		syncLabels[meta.LabelVShardRole] = obs
	}
	if err := r.syncPodLabels(ctx, existing, syncLabels); err != nil {
		return err
	}
	if err := r.syncPodAnnotations(ctx, existing, storageAnnotations(h, id.Shard)); err != nil {
		return err
	}
	return r.syncInstanceWorkloadsFP(ctx, existing, wantFP)
}

func (r *Reconciler) createStoragePod(
	ctx context.Context,
	h *cluster.Handle,
	instance string,
	id storageID,
	wantFP, wantTrust string,
) error {
	name := id.Name(instance)
	walDir := dataMountPath
	mounts := []corev1.VolumeMount{{Name: "data", MountPath: dataMountPath}}
	vols := []corev1.Volume{{
		Name: "data",
		VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: id.DataPVC(instance)},
		},
	}}
	if walEnabled(h) {
		walDir = "/wal"
		mounts = append(mounts, corev1.VolumeMount{Name: "wal", MountPath: "/wal"})
		vols = append(vols, corev1.Volume{
			Name: "wal",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: id.WalPVC(instance)},
			},
		})
	}

	env := make([]corev1.EnvVar, 0, 8)
	env = append(env,
		corev1.EnvVar{Name: envTTMemtxDir, Value: dataMountPath},
		corev1.EnvVar{Name: envTTWalDir, Value: walDir},
		corev1.EnvVar{Name: envTTInstanceName, Value: name},
	)
	env = append(env, CredentialEnv(h)...)
	var err error
	vols, mounts, err = AppendServerTLS(ctx, r.Client, h, vols, mounts)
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
		Resources:    storageResources(h),
		VolumeMounts: mounts,
		// Probe metrics HTTP, not iproto TCP — TLS on :3301 makes kubelet SSL noise.
		ReadinessProbe: k8sbuild.HTTPProbe("/metrics", DefaultMetricsPort, 5, 5),
		LivenessProbe:  k8sbuild.HTTPProbe("/metrics", DefaultMetricsPort, 15, 10),
	}
	if err := applyAppContainerMutator(h, &app, RoleStorage, name); err != nil {
		return err
	}

	extras, err := mergePodExtrasMutator(h, RoleStorage, name, storageExtras(h))
	if err != nil {
		return err
	}

	pod := &corev1.Pod{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), storageLabels(h, instance, id)),
		Spec:       k8sbuild.AlwaysPodSpec([]corev1.Container{app}, vols),
	}
	applyPodExtras(&pod.Spec, containerNameTarantool, extras, &pod.ObjectMeta)
	applyPodTemplateAnnotations(pod, storageAnnotations(h, id.Shard))
	applyConfigRestartAnnotation(pod, h)
	applyTrustBundleAnnotation(pod, wantTrust)
	applyInstanceWorkloadsFP(pod, wantFP)
	applyScheduling(&pod.Spec, h, RoleStorage)
	pod.Spec.SecurityContext = appPodSecurityContext(h)
	// Headless A-record for iproto listen/advertise: {pod}.{storage-N}.{ns}.svc
	pod.Spec.Hostname = name
	pod.Spec.Subdomain = id.ServiceName(instance)
	applyInstanceManager(pod, r.DefaultInstanceManagerImage)
	applyElectionPreStop(pod, h, RoleStorage)
	if err := controllerutil.SetControllerReference(h.Object, pod, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.Object(pod); err != nil {
		return err
	}
	return r.Client.Create(ctx, pod)
}

func (r *Reconciler) ensureSizedPVC(ctx context.Context, h *cluster.Handle, name, size, storageClass string, labels map[string]string) error {
	spec, err := pvcSpecForSize(size, storageClass)
	if err != nil {
		return err
	}
	return r.ensurePVCFromTemplate(ctx, h, name, spec, labels)
}

func (r *Reconciler) ensurePVCFromTemplate(ctx context.Context, h *cluster.Handle, name string, spec corev1.PersistentVolumeClaimSpec, labels map[string]string) error {
	key := types.NamespacedName{Namespace: h.Namespace(), Name: name}
	pvc := &corev1.PersistentVolumeClaim{}
	if err := r.Client.Get(ctx, key, pvc); err == nil {
		if pvcUnusable(pvc) {
			return fmt.Errorf("pvc %s is unusable (phase=%s); refuse blind recreate — fix or annotate recovery", name, pvc.Status.Phase)
		}
		return nil
	} else if !apierrors.IsNotFound(err) {
		return err
	}
	pvc = &corev1.PersistentVolumeClaim{
		ObjectMeta: k8sbuild.ObjectMeta(name, h.Namespace(), labels),
		Spec:       spec,
	}
	if err := controllerutil.SetControllerReference(h.Object, pvc, r.Scheme); err != nil {
		return err
	}
	if err := k8scheck.PVC(pvc); err != nil {
		return err
	}
	return r.Client.Create(ctx, pvc)
}

func (r *Reconciler) deleteOrphansByRole(
	ctx context.Context,
	h *cluster.Handle,
	instance, role string,
	wanted map[string]struct{},
) error {
	var pods corev1.PodList
	if err := r.Client.List(ctx, &pods, client.InNamespace(h.Namespace()), client.MatchingLabels(baseLabels(instance, role))); err != nil {
		return err
	}
	for i := range pods.Items {
		p := &pods.Items[i]
		if !metav1.IsControlledBy(p, h.Object) {
			continue
		}
		if _, ok := wanted[p.Name]; ok {
			continue
		}
		if role == RoleStorage && !AllowStorageScaleDown(h) {
			// Leave surplus storage pods; controller surfaces ScaleDownBlocked in status.
			continue
		}
		if err := r.Client.Delete(ctx, p); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// AllowStorageScaleDown reports whether surplus storage pods may be deleted.
func AllowStorageScaleDown(h *cluster.Handle) bool {
	if h.Plat.ScaleDownPolicy == meta.ScaleDownPolicyForce {
		return true
	}
	if h.Object.GetAnnotations() != nil && h.Object.GetAnnotations()[meta.AnnotationAllowScaleDown] == "true" {
		return true
	}
	return false
}

// ListSurplusStoragePods returns owned storage pod names not in desired topology.
func (r *Reconciler) ListSurplusStoragePods(ctx context.Context, h *cluster.Handle) ([]string, error) {
	instance := ClusterInstance(h)
	wanted := map[string]struct{}{}
	ss, sr := storageDesired(h)
	for s := 0; s < ss; s++ {
		for rep := 0; rep < sr; rep++ {
			wanted[storageID{Shard: s, Replica: rep}.Name(instance)] = struct{}{}
		}
	}
	var pods corev1.PodList
	if err := r.Client.List(ctx, &pods, client.InNamespace(h.Namespace()), client.MatchingLabels(baseLabels(instance, RoleStorage))); err != nil {
		return nil, err
	}
	var surplus []string
	for i := range pods.Items {
		p := &pods.Items[i]
		if !metav1.IsControlledBy(p, h.Object) {
			continue
		}
		if _, ok := wanted[p.Name]; !ok {
			surplus = append(surplus, p.Name)
		}
	}
	sort.Strings(surplus)
	return surplus, nil
}

// HasSurplusStoragePods is true when owned storage pods exceed desired topology.
func (r *Reconciler) HasSurplusStoragePods(ctx context.Context, h *cluster.Handle) (bool, error) {
	s, err := r.ListSurplusStoragePods(ctx, h)
	return len(s) > 0, err
}
