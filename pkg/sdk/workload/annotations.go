package workload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
)

type annotationKV struct {
	K string `json:"K"`
	V string `json:"V"`
}

func isOperatorManagedAnnotation(key string) bool {
	return platform.IsOperatorManaged(key)
}

func platformAnnotationsForRole(h *cluster.Handle, role string) map[string]string {
	if h == nil {
		return nil
	}
	var raw map[string]string
	switch role {
	case RoleStorage:
		raw = h.Plat.Storage.TemplateAnnotations
	case RoleRouter:
		raw = h.Plat.Router.TemplateAnnotations
	case RoleEtcd:
		raw = h.Plat.Etcd.PodAnnotations
	case RoleTCM:
		raw = h.Plat.TCM.TemplateAnnotations
	}
	return filterUserAnnotations(raw)
}

func filterUserAnnotations(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if isOperatorManagedAnnotation(k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func storageAnnotations(h *cluster.Handle, shard int) map[string]string {
	out := map[string]string{}
	for k, v := range platformAnnotationsForRole(h, RoleStorage) {
		out[k] = v
	}
	applyStorageShardTemplateAnnotations(out, h, shard)
	if len(out) == 0 {
		return nil
	}
	return out
}

func applyStorageShardTemplateAnnotations(dst map[string]string, h *cluster.Handle, shard int) {
	if h == nil || len(h.Plat.Storage.ShardTemplateAnnots) == 0 {
		return
	}
	for k, v := range filterUserAnnotations(h.Plat.Storage.ShardTemplateAnnots[fmt.Sprintf("%d", shard)]) {
		dst[k] = v
	}
}

func applyPodTemplateAnnotations(pod *corev1.Pod, anns map[string]string) {
	if pod == nil || len(anns) == 0 {
		return
	}
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	for k, v := range anns {
		pod.Annotations[k] = v
	}
}

func (r *Reconciler) syncPodAnnotations(ctx context.Context, pod *corev1.Pod, want map[string]string) error {
	if len(want) == 0 {
		return nil
	}
	needPatch := false
	for k, v := range want {
		if pod.Annotations[k] != v {
			needPatch = true
			break
		}
	}
	if !needPatch {
		return nil
	}
	base := pod.DeepCopy()
	if pod.Annotations == nil {
		pod.Annotations = map[string]string{}
	}
	for k, v := range want {
		pod.Annotations[k] = v
	}
	return r.Client.Patch(ctx, pod, client.MergeFrom(base))
}

func annotationsFingerprint(anns map[string]string) string {
	if len(anns) == 0 {
		return ""
	}
	keys := make([]string, 0, len(anns))
	for k := range anns {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]annotationKV, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, annotationKV{k, anns[k]})
	}
	raw, err := json.Marshal(pairs)
	if err != nil {
		return "err:" + err.Error()
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

func roleAnnotationsFingerprint(h *cluster.Handle) string {
	if h == nil {
		return ""
	}
	parts := []string{}
	if v := annotationsFingerprint(platformAnnotationsForRole(h, RoleStorage)); v != "" {
		parts = append(parts, "s="+v)
	}
	if byShard := h.Plat.Storage.ShardTemplateAnnots; len(byShard) > 0 {
		keys := make([]string, 0, len(byShard))
		for k := range byShard {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if v := annotationsFingerprint(filterUserAnnotations(byShard[k])); v != "" {
				parts = append(parts, "s"+k+"="+v)
			}
		}
	}
	if v := annotationsFingerprint(platformAnnotationsForRole(h, RoleRouter)); v != "" {
		parts = append(parts, "r="+v)
	}
	if v := annotationsFingerprint(platformAnnotationsForRole(h, RoleEtcd)); v != "" {
		parts = append(parts, "e="+v)
	}
	if v := annotationsFingerprint(platformAnnotationsForRole(h, RoleTCM)); v != "" {
		parts = append(parts, "t="+v)
	}
	return strings.Join(parts, ",")
}
