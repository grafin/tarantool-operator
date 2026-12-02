package discovery

import (
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	godiscovery "github.com/tarantool/go-discovery"
	sdkmeta "tarantool-operator/pkg/sdk/meta"
	"tarantool-operator/pkg/sdk/platform"
	"tarantool-operator/pkg/sdk/workload/meta"
)

const labelGroupName = platform.LabelGroup

// InstanceFromPod maps a Running workload pod to a go-discovery Instance (static classifier).
func InstanceFromPod(pod corev1.Pod) (godiscovery.Instance, error) {
	role := pod.Labels[meta.LabelRole]
	if role != meta.RoleStorage && role != meta.RoleRouter {
		return godiscovery.Instance{}, fmt.Errorf("pod %s: unsupported role %q", pod.Name, role)
	}
	replicaset := pod.Labels[meta.LabelShard]
	if replicaset == "" {
		replicaset = pod.Spec.Subdomain
	}
	group := pod.Labels[labelGroupName]
	if group == "" {
		group = groupFromReplicasetName(replicaset)
	}
	headless := replicaset
	if headless == "" {
		headless = group
	}
	host := fmt.Sprintf("%s.%s.%s.svc.cluster.local", pod.Name, headless, pod.Namespace)
	uri := fmt.Sprintf("%s:%d", host, sdkmeta.DefaultAppPort)
	mode := godiscovery.ModeRO
	if ann := pod.Annotations[meta.AnnotationObservedRole]; ann == meta.VShardRolePrimary {
		mode = godiscovery.ModeRW
	} else if pod.Labels[meta.LabelVShardRole] == meta.VShardRolePrimary {
		mode = godiscovery.ModeRW
	} else if role == meta.RoleStorage && pod.Labels[meta.LabelReplica] == "0" {
		mode = godiscovery.ModeRW
	}
	return godiscovery.Instance{
		Group:      group,
		Replicaset: replicaset,
		Name:       pod.Name,
		Mode:       mode,
		URI:        []string{uri},
		Labels:     copyLabels(pod.Labels),
	}, nil
}

// InstancesFromPods builds static instance list from Kubernetes pods (CE / file mode).
func InstancesFromPods(pods []corev1.Pod) []godiscovery.Instance {
	out := make([]godiscovery.Instance, 0, len(pods))
	for i := range pods {
		p := pods[i]
		if p.Status.Phase != corev1.PodRunning {
			continue
		}
		inst, err := InstanceFromPod(p)
		if err != nil {
			continue
		}
		out = append(out, inst)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func copyLabels(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func groupFromReplicasetName(rs string) string {
	rs = strings.TrimSpace(rs)
	if rs == "" {
		return ""
	}
	i := strings.LastIndex(rs, "-")
	if i <= 0 {
		return rs
	}
	suffix := rs[i+1:]
	for _, c := range suffix {
		if c < '0' || c > '9' {
			return rs
		}
	}
	return rs[:i]
}
