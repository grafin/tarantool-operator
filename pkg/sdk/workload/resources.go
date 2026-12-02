package workload

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"

	"tarantool-operator/pkg/sdk/cluster"
)

func storageResources(h *cluster.Handle) corev1.ResourceRequirements {
	if h == nil {
		return corev1.ResourceRequirements{}
	}
	return h.Plat.Storage.Resources
}

func routerResources(h *cluster.Handle) corev1.ResourceRequirements {
	if h == nil {
		return corev1.ResourceRequirements{}
	}
	return h.Plat.Router.Resources
}

func etcdResources(h *cluster.Handle) corev1.ResourceRequirements {
	if h == nil {
		return corev1.ResourceRequirements{}
	}
	return h.Plat.Etcd.Resources
}

func resourcesFingerprint(r corev1.ResourceRequirements) string {
	if len(r.Requests) == 0 && len(r.Limits) == 0 && len(r.Claims) == 0 {
		return ""
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return "err:" + err.Error()
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

func containerResourcesNeedRecreate(pod *corev1.Pod, containerName string, want corev1.ResourceRequirements) bool {
	if pod == nil {
		return false
	}
	for i := range pod.Spec.Containers {
		c := &pod.Spec.Containers[i]
		if c.Name != containerName {
			continue
		}
		return !equality.Semantic.DeepEqual(c.Resources, want)
	}
	return true
}

// etcdPodSecurityContext returns pod-level security for etcd (Spec override or bitnami default).
func etcdPodSecurityContext(h *cluster.Handle) *corev1.PodSecurityContext {
	if h != nil && h.Plat.Etcd.PodSecurityContext != nil {
		return h.Plat.Etcd.PodSecurityContext.DeepCopy()
	}
	fsGroup := DefaultEtcdFSGroup
	return &corev1.PodSecurityContext{FSGroup: &fsGroup}
}

func appPodSecurityContext(_ *cluster.Handle) *corev1.PodSecurityContext {
	fsGroup := DefaultAppFSGroup
	return &corev1.PodSecurityContext{FSGroup: &fsGroup}
}

func podSecurityContextNeedsRecreate(pod *corev1.Pod, want *corev1.PodSecurityContext) bool {
	if pod == nil || want == nil {
		return false
	}
	got := pod.Spec.SecurityContext
	if got == nil {
		return want.FSGroup != nil || want.RunAsUser != nil || want.RunAsGroup != nil
	}
	if want.FSGroup == nil {
		return got.FSGroup != nil
	}
	if got.FSGroup == nil {
		return true
	}
	return *got.FSGroup != *want.FSGroup
}
