// Package validate holds TcsCluster Spec validation.
package validate

import (
	"fmt"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
)

func validateScheduler(s *tcsv1.SchedulerSpec) error {
	if s == nil || (s.Enabled != nil && !*s.Enabled) {
		return nil
	}
	if s.Replicas < 0 {
		return fmt.Errorf("scheduler.replicas must be >= 0")
	}
	if s.Port < 0 {
		return fmt.Errorf("scheduler.port must be >= 0")
	}
	return nil
}
