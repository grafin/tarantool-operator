package config

import (
	"fmt"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
	"tarantool-operator/pkg/sdk/topology"
)

// CollectConfigContext returns config.context env bindings for pod Secret refs.
func CollectConfigContext(h *cluster.Handle) map[string]any {
	return map[string]any{
		yamlKeyConfig: map[string]any{
			yamlKeyContext: configContextMap(h),
		},
	}
}

// CollectCredentials returns credentials.users with config.context placeholders only.
func CollectCredentials(h *cluster.Handle) map[string]any {
	return map[string]any{
		yamlKeyCredentials: map[string]any{
			"users": credentialUsersMap(h, ttClientUser(h)),
		},
	}
}

// CollectReplicationSettings returns operator-owned replication.failover and autoexpel.
func CollectReplicationSettings(h *cluster.Handle) map[string]any {
	out := map[string]any{
		"failover": replicationFailover(h),
	}
	if autoexpel := collectAutoExpel(h); len(autoexpel) > 0 {
		out["autoexpel"] = autoexpel
	}
	return map[string]any{yamlKeyReplication: out}
}

func collectAutoExpel(h *cluster.Handle) []map[string]any {
	if h == nil || h.Object == nil {
		return nil
	}
	if a := h.Object.GetAnnotations(); a == nil || a[platform.AnnBootstrapDone] == "" {
		return nil
	}
	names := ReplicasetNamesFromGroup(h.Config.Hierarchy, "storages")
	if len(names) == 0 {
		ss, _ := topology.StorageShardsRF(h.Plat.Topology)
		names = make([]string, 0, ss)
		for s := 0; s < ss; s++ {
			names = append(names, fmt.Sprintf("replicaset-storage-%d", s))
		}
	}
	if len(names) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(names))
	for _, name := range names {
		out = append(out, map[string]any{yamlKeyPrefix: name})
	}
	return out
}
