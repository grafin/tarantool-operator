package backup

import (
	"fmt"
	"strings"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/topology"
)

// StorageMember is one backup/restore target (pod + shard/replica indices for S3 paths).
type StorageMember struct {
	PodName     string
	HeadlessSvc string
	Shard       int
	Replica     int
}

// EnumerateStorageMembers lists storage pods for backup/restore Jobs.
func EnumerateStorageMembers(h *cluster.Handle) ([]StorageMember, error) {
	if h == nil {
		return nil, fmt.Errorf("handle required")
	}
	shards, rf := topology.StorageShardsRF(h.Plat.Topology)
	if shards < 1 || rf < 1 {
		return nil, fmt.Errorf("storage topology required in spec.config.groups")
	}
	instance := h.Instance()
	out := make([]StorageMember, 0, shards*rf)
	for s := 0; s < shards; s++ {
		for r := 0; r < rf; r++ {
			pod := fmt.Sprintf("%s-storage-%d-%d", instance, s, r)
			out = append(out, StorageMember{
				PodName:     pod,
				HeadlessSvc: fmt.Sprintf("%s-storage-%d", instance, s),
				Shard:       s,
				Replica:     r,
			})
		}
	}
	return out, nil
}

// BootstrapStoragePod returns the first storage pod used for restore-creds console.
func BootstrapStoragePod(h *cluster.Handle) string {
	members, err := EnumerateStorageMembers(h)
	if err != nil {
		return fmt.Sprintf("%s-storage-0-0", h.Instance())
	}
	if len(members) == 0 {
		return fmt.Sprintf("%s-storage-0-0", h.Instance())
	}
	return members[0].PodName
}

// BackupTargetsEnv encodes backup targets for the orchestrator script.
// Format: pod:headless:shard:replica;...
func BackupTargetsEnv(members []StorageMember) string {
	if len(members) == 0 {
		return ""
	}
	parts := make([]string, 0, len(members))
	for _, m := range members {
		parts = append(parts, fmt.Sprintf("%s:%s:%d:%d", m.PodName, m.HeadlessSvc, m.Shard, m.Replica))
	}
	return strings.Join(parts, ";")
}
