// Package validate holds TqeCluster Spec validation.
package validate

import (
	"fmt"
	"strings"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
)

func validateQueues(queues []tqev1.QueueSpec) error {
	seen := map[string]struct{}{}
	for _, q := range queues {
		name := strings.TrimSpace(q.Name)
		if name == "" {
			return fmt.Errorf("queues[].name is required")
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("duplicate queue name %q", name)
		}
		seen[name] = struct{}{}
	}
	return nil
}
