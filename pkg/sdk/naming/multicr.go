package naming

import "fmt"

// ReplicasetName returns RFC replicaset CR name: {group}-{NNN} (e.g. storages-001).
func ReplicasetName(group string, index int) string {
	return fmt.Sprintf("%s-%03d", group, index)
}

// InstanceName returns RFC instance name: {replicaset}-{ordinal}.
func InstanceName(replicaset string, ordinal int) string {
	return fmt.Sprintf("%s-%d", replicaset, ordinal)
}
